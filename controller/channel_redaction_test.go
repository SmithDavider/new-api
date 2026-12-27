package controller

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stringPointer(value string) *string {
	return &value
}

func TestChannelForReaderRedactsSensitiveFields(t *testing.T) {
	headerOverride := `{"X-Key":"hidden-header"}`
	paramOverride := `{"model":"hidden-param"}`
	setting := `{"proxy":"http://hidden-proxy","system_prompt":"hidden-prompt","pass_through_body_enabled":true,"force_format":true,"http_protocol":"http1","http2_connection_shards":2}`
	otherSettings := `{"advanced_custom":{"routes":[{"auth":{"value":"hidden-plugin"}}]},"upstream_model_update_check_enabled":true,"upstream_model_update_last_detected_models":["pending-model"]}`
	otherInfo := `{"status_reason":"auto","error":"hidden-error"}`
	stored := &model.Channel{
		Id:             42,
		Key:            "short-key\nlong-private-credential",
		HeaderOverride: &headerOverride,
		ParamOverride:  &paramOverride,
		Setting:        &setting,
		OtherSettings:  otherSettings,
		OtherInfo:      otherInfo,
		ChannelInfo: model.ChannelInfo{
			IsMultiKey:             true,
			MultiKeySize:           2,
			MultiKeyDisabledReason: map[int]string{0: "hidden-reason"},
			MultiKeyDisabledTime:   map[int]int64{0: 123},
		},
	}

	publicView := channelForReader(stored, false)
	assert.Empty(t, publicView.Key)
	assert.Nil(t, publicView.HeaderOverride)
	assert.Nil(t, publicView.ParamOverride)
	assert.Empty(t, publicView.OtherInfo)
	assert.True(t, publicView.HasParamOverride)
	assert.Nil(t, publicView.ChannelInfo.MultiKeyDisabledReason)
	assert.Nil(t, publicView.ChannelInfo.MultiKeyDisabledTime)

	require.NotNil(t, publicView.Setting)
	var routing map[string]any
	require.NoError(t, common.Unmarshal([]byte(*publicView.Setting), &routing))
	assert.Equal(t, true, routing["pass_through_body_enabled"])
	assert.Equal(t, true, routing["force_format"])
	assert.Equal(t, "http1", routing["http_protocol"])
	assert.Equal(t, float64(2), routing["http2_connection_shards"])
	assert.NotContains(t, routing, "proxy")
	assert.NotContains(t, routing, "system_prompt")

	assert.Contains(t, publicView.OtherSettings, "pending-model")
	assert.NotContains(t, publicView.OtherSettings, "hidden-plugin")
	assert.Contains(t, publicView.OtherSettings, "upstream_model_update_check_enabled")

	encoded, err := common.Marshal(publicView)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"key":""`)
	assert.NotContains(t, string(encoded), "hidden-")

	// Projection must not mutate the stored object.
	assert.Equal(t, "short-key\nlong-private-credential", stored.Key)
	assert.Equal(t, &headerOverride, stored.HeaderOverride)
	assert.Equal(t, &paramOverride, stored.ParamOverride)
	assert.Equal(t, &setting, stored.Setting)
	assert.Equal(t, otherSettings, stored.OtherSettings)
	assert.Equal(t, otherInfo, stored.OtherInfo)
	assert.Equal(t, map[int]string{0: "hidden-reason"}, stored.ChannelInfo.MultiKeyDisabledReason)

	fullView := channelForReader(stored, true)
	assert.Empty(t, fullView.Key)
	assert.Equal(t, stored.HeaderOverride, fullView.HeaderOverride)
	assert.Equal(t, stored.ParamOverride, fullView.ParamOverride)
	assert.Equal(t, stored.Setting, fullView.Setting)
	assert.Equal(t, stored.OtherSettings, fullView.OtherSettings)
	assert.Equal(t, stored.OtherInfo, fullView.OtherInfo)
	assert.Nil(t, fullView.ChannelInfo.MultiKeyDisabledReason)
	assert.Nil(t, fullView.ChannelInfo.MultiKeyDisabledTime)

	assert.Empty(t, channelForReader(nil, false).Id)
}

func TestChannelsForReaderUsesChannelSensitiveWrite(t *testing.T) {
	headerOverride := `{"X-Key":"hidden-header"}`
	stored := []*model.Channel{{
		Id:             7,
		Name:           "routing-only",
		HeaderOverride: &headerOverride,
		Key:            "secret-key",
		ChannelInfo:    model.ChannelInfo{IsMultiKey: true},
	}}

	rootCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	rootCtx.Set("id", 1)
	rootCtx.Set("role", common.RoleRootUser)
	rootView := channelsForReader(rootCtx, stored)
	require.Len(t, rootView, 1)
	assert.Equal(t, stored[0].HeaderOverride, rootView[0].HeaderOverride)

	adminCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
	adminCtx.Set("id", 987654)
	adminCtx.Set("role", common.RoleAdminUser)
	adminView := channelsForReader(adminCtx, stored)
	require.Len(t, adminView, 1)
	assert.Empty(t, adminView[0].Key)
	assert.Nil(t, adminView[0].HeaderOverride)
}

func TestChannelKeyPreview(t *testing.T) {
	assert.Equal(t, "****", channelKeyPreview("short"))
	assert.Equal(t, "****", channelKeyPreview("0123456789abcde"))
	assert.Equal(t, "0123****", channelKeyPreview("0123456789abcdef"))
	assert.Equal(t, "****", channelKeyPreview("密钥密钥密钥密钥密钥"))
}

func TestModelUpdateSettingsFiltersSensitiveFields(t *testing.T) {
	raw := `{"advanced_custom":{"routes":[{"auth":{"value":"hidden-plugin"}}]},"upstream_model_update_check_enabled":true,"upstream_model_update_last_detected_models":["pending-model"]}`
	filtered := modelUpdateSettings(raw)
	assert.Contains(t, filtered, "pending-model")
	assert.Contains(t, filtered, "upstream_model_update_check_enabled")
	assert.NotContains(t, filtered, "hidden-plugin")
	assert.NotContains(t, filtered, "advanced_custom")
	assert.Empty(t, modelUpdateSettings(""))
	assert.Empty(t, modelUpdateSettings("not-json"))
}
