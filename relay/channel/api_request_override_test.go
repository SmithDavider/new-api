package channel

import (
	"net/http"
	"net/http/httptest"
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestValidateHeaderOverrideMap(t *testing.T) {
	tests := []struct {
		name    string
		value   map[string]interface{}
		wantErr bool
	}{
		{name: "valid", value: map[string]interface{}{"X-Test": "value", "Authorization": "Bearer {api_key}", "*": true}},
		{name: "empty name", value: map[string]interface{}{"": "value"}, wantErr: true},
		{name: "invalid name", value: map[string]interface{}{"Bad Header": "value"}, wantErr: true},
		{name: "crlf", value: map[string]interface{}{"X-Test": "one\r\ntwo"}, wantErr: true},
		{name: "hop by hop", value: map[string]interface{}{"Upgrade": "websocket"}, wantErr: true},
		{name: "content length", value: map[string]interface{}{"Content-Length": "42"}, wantErr: true},
		{name: "non string", value: map[string]interface{}{"X-Test": true}, wantErr: true},
		{name: "invalid regex", value: map[string]interface{}{"re:(": true}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateHeaderOverrideMap(tt.value)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestProcessHeaderOverrideSkipsProtectedAndInvalidEntries(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ApiKey: "sk-upstream",
		HeadersOverride: map[string]interface{}{
			"X-Test":     "ok",
			"Connection": "close",
			"Bad Header": "bad",
			"X-Break":    "one\r\ntwo",
		},
	}}

	headers, err := processHeaderOverride(info, ctx)
	require.NoError(t, err)
	require.Equal(t, "ok", headers["x-test"])
	require.NotContains(t, headers, "connection")
	require.NotContains(t, headers, "bad header")
	require.NotContains(t, headers, "x-break")
}
