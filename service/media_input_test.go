package service

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relaytypes "github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testPNGBase64(t *testing.T) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 5, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 5; x++ {
			img.SetNRGBA(x, y, color.NRGBA{
				R: byte(255 - x*17),
				G: byte(250 - y*23),
				B: byte(248 - (x+y)*19),
				A: 255,
			})
		}
	}
	var pngBuf bytes.Buffer
	require.NoError(t, png.Encode(&pngBuf, img))
	return base64.StdEncoding.EncodeToString(pngBuf.Bytes())
}

func TestDecodeBase64PayloadVariants(t *testing.T) {
	payload := []byte{0xfb, 0xff, 0xfe, 0x00, 0x41}
	wantCanonical := base64.StdEncoding.EncodeToString(payload)
	cases := []struct {
		name string
		raw  string
	}{
		{"standard padded", base64.StdEncoding.EncodeToString(payload)},
		{"standard unpadded", base64.RawStdEncoding.EncodeToString(payload)},
		{"url padded", base64.URLEncoding.EncodeToString(payload)},
		{"url unpadded", base64.RawURLEncoding.EncodeToString(payload)},
	}
	require.Contains(t, base64.RawURLEncoding.EncodeToString(payload), "-")
	require.Contains(t, base64.RawURLEncoding.EncodeToString(payload), "_")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			decoded, normalized, err := decodeBase64Payload(" \n" + tc.raw + "\t")
			require.NoError(t, err)
			assert.Equal(t, payload, decoded)
			assert.Equal(t, wantCanonical, normalized)
		})
	}

	_, _, err := decodeBase64Payload("not base64!")
	require.Error(t, err)
	assert.False(t, IsMediaInputError(err))
}

func TestDecodeBase64ImageDataAcceptsVariantsAndMarksInvalidMedia(t *testing.T) {
	stdB64 := testPNGBase64(t)
	pngBytes, err := base64.StdEncoding.DecodeString(stdB64)
	require.NoError(t, err)
	variants := []string{
		stdB64,
		base64.RawStdEncoding.EncodeToString(pngBytes),
		base64.URLEncoding.EncodeToString(pngBytes),
		base64.RawURLEncoding.EncodeToString(pngBytes),
		"data:image/png;base64," + base64.RawURLEncoding.EncodeToString(pngBytes),
	}
	for i, data := range variants {
		t.Run(fmt.Sprintf("variant-%d", i), func(t *testing.T) {
			cfg, format, normalized, err := DecodeBase64ImageData(data)
			require.NoError(t, err)
			assert.Equal(t, 5, cfg.Width)
			assert.Equal(t, 4, cfg.Height)
			assert.Equal(t, "png", format)
			assert.Equal(t, stdB64, normalized)
		})
	}

	corrupt := strings.Repeat("A", 75) + "!" + strings.Repeat("A", 20)
	for _, data := range []string{"", corrupt, base64.StdEncoding.EncodeToString([]byte("not an image payload"))} {
		_, _, _, err := DecodeBase64ImageData(data)
		require.Error(t, err)
		assert.True(t, IsMediaInputError(err))
	}
}

func TestGetImageConfigMarksInvalidBase64Media(t *testing.T) {
	stdB64 := testPNGBase64(t)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())

	cfg, format, err := GetImageConfig(ctx, relaytypes.NewBase64FileSource(stdB64, "image/png"))
	require.NoError(t, err)
	assert.Equal(t, 5, cfg.Width)
	assert.Equal(t, 4, cfg.Height)
	assert.Equal(t, "png", format)

	corrupt := strings.Repeat("A", 75) + "!" + strings.Repeat("A", 20)
	_, _, err = GetImageConfig(ctx, relaytypes.NewBase64FileSource(corrupt, "image/webp"))
	require.Error(t, err)
	assert.True(t, IsMediaInputError(err))

	_, _, err = GetImageConfig(ctx, relaytypes.NewBase64FileSource(base64.StdEncoding.EncodeToString([]byte("not an image")), "image/webp"))
	require.Error(t, err)
	assert.True(t, IsMediaInputError(err))
}

func TestEstimateRequestTokenPropagatesMediaInputError(t *testing.T) {
	previousCountToken := constant.CountToken
	previousGetMediaToken := constant.GetMediaToken
	previousGetMediaTokenNotStream := constant.GetMediaTokenNotStream
	constant.CountToken = true
	constant.GetMediaToken = true
	constant.GetMediaTokenNotStream = true
	t.Cleanup(func() {
		constant.CountToken = previousCountToken
		constant.GetMediaToken = previousGetMediaToken
		constant.GetMediaTokenNotStream = previousGetMediaTokenNotStream
	})

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	common.SetContextKey(ctx, constant.ContextKeyOriginalModel, "gpt-4o")
	corrupt := strings.Repeat("A", 75) + "!" + strings.Repeat("A", 20)
	meta := &relaytypes.TokenCountMeta{
		TokenType: relaytypes.TokenTypeTextNumber,
		Files: []*relaytypes.FileMeta{{
			FileType: relaytypes.FileTypeImage,
			Source:   relaytypes.NewBase64FileSource(corrupt, "image/webp"),
			Detail:   "high",
		}},
	}
	info := &relaycommon.RelayInfo{RelayFormat: relaytypes.RelayFormatOpenAI, IsStream: true}

	_, err := EstimateRequestToken(ctx, meta, info)
	require.Error(t, err)
	assert.True(t, IsMediaInputError(err))
}
