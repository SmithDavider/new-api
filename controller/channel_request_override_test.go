package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func stringPtr(value string) *string {
	return &value
}

func TestValidateChannelRequestOverridesAcceptsSafeOverrides(t *testing.T) {
	channel := &model.Channel{
		ParamOverride:  stringPtr(`{"temperature":0.2,"operations":[{"path":"max_tokens","mode":"set","value":2048}]}`),
		HeaderOverride: stringPtr(`{"X-Trace":"demo","Authorization":"Bearer {api_key}","*":true}`),
	}

	require.NoError(t, validateChannelRequestOverrides(channel))
}

func TestValidateChannelRequestOverridesRejectsProtectedFields(t *testing.T) {
	tests := []struct {
		name          string
		paramOverride string
	}{
		{name: "legacy stream", paramOverride: `{"stream":true}`},
		{name: "legacy model", paramOverride: `{"model":"other-model"}`},
		{name: "operation set stream", paramOverride: `{"operations":[{"path":"stream","mode":"set","value":true}]}`},
		{name: "operation move model", paramOverride: `{"operations":[{"from":"model","to":"x","mode":"move"}]}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			channel := &model.Channel{ParamOverride: stringPtr(tt.paramOverride)}
			require.Error(t, validateChannelRequestOverrides(channel))
		})
	}
}

func TestValidateChannelRequestOverridesRejectsUnsafeHeaders(t *testing.T) {
	tests := []struct {
		name           string
		headerOverride string
	}{
		{name: "empty name", headerOverride: `{"":"value"}`},
		{name: "invalid name", headerOverride: `{"Bad Header":"value"}`},
		{name: "line break", headerOverride: `{"X-Test":"one\r\ntwo"}`},
		{name: "hop by hop", headerOverride: `{"Connection":"close"}`},
		{name: "content length", headerOverride: `{"Content-Length":"10"}`},
		{name: "non string", headerOverride: `{"X-Test":42}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			channel := &model.Channel{HeaderOverride: stringPtr(tt.headerOverride)}
			require.Error(t, validateChannelRequestOverrides(channel))
		})
	}
}

func TestParseChannelOverrideObjectRejectsArrays(t *testing.T) {
	_, err := parseChannelOverrideObject(common.GetPointer(`[]`), "param_override")
	require.Error(t, err)
}
