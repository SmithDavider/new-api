package relay

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newPassThroughBodyContext(t *testing.T, payload string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)

	storage, err := common.CreateBodyStorage([]byte(payload))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, storage.Close())
	})

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	ctx.Set(common.KeyBodyStorage, storage)
	return ctx
}

func readPassThroughBody(t *testing.T, reader io.Reader, closer io.Closer) string {
	t.Helper()
	body, err := io.ReadAll(reader)
	require.NoError(t, err)
	if closer != nil {
		require.NoError(t, closer.Close())
	}
	return string(body)
}

func TestBuildPassThroughRequestBodyAppliesBodyOverrideToJSON(t *testing.T) {
	ctx := newPassThroughBodyContext(t, `{"model":"gpt-5","temperature":0.8,"stream":true}`)
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ParamOverride: map[string]interface{}{
			"temperature": 0.2,
		},
	}}

	reader, closer, apiErr := buildPassThroughRequestBody(ctx, info)
	require.Nil(t, apiErr)
	body := readPassThroughBody(t, reader, closer)

	var payload map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(body), &payload))
	require.Equal(t, 0.2, payload["temperature"])
	require.Equal(t, "gpt-5", payload["model"])
	require.Equal(t, true, payload["stream"])
}

func TestBuildPassThroughRequestBodyPreservesNonJSONBody(t *testing.T) {
	payload := "event: ping\ndata: not-json\n\n"
	ctx := newPassThroughBodyContext(t, payload)
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ParamOverride: map[string]interface{}{
			"temperature": 0.2,
		},
	}}

	reader, closer, apiErr := buildPassThroughRequestBody(ctx, info)
	require.Nil(t, apiErr)
	require.Equal(t, payload, readPassThroughBody(t, reader, closer))
}

func TestBuildPassThroughRequestBodyRejectsProtectedField(t *testing.T) {
	ctx := newPassThroughBodyContext(t, `{"model":"gpt-5","stream":true}`)
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ParamOverride: map[string]interface{}{
			"stream": false,
		},
	}}

	reader, closer, apiErr := buildPassThroughRequestBody(ctx, info)
	require.Nil(t, reader)
	require.Nil(t, closer)
	require.NotNil(t, apiErr)
	require.Contains(t, strings.ToLower(apiErr.Error()), "protected field")
}
