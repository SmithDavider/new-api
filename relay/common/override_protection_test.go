package common

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateParamOverrideSecurity(t *testing.T) {
	tests := []struct {
		name    string
		value   map[string]interface{}
		wantErr bool
	}{
		{
			name:  "safe legacy override",
			value: map[string]interface{}{"temperature": 0.2},
		},
		{
			name:  "nested model field is not protected",
			value: map[string]interface{}{"messages.0.model": "metadata"},
		},
		{
			name:    "legacy stream",
			value:   map[string]interface{}{"stream": true},
			wantErr: true,
		},
		{
			name: "operation with json path prefix",
			value: map[string]interface{}{"operations": []interface{}{
				map[string]interface{}{"path": "$.stream", "mode": "set", "value": true},
			}},
			wantErr: true,
		},
		{
			name: "header operation named stream is allowed",
			value: map[string]interface{}{"operations": []interface{}{
				map[string]interface{}{"path": "stream", "mode": "set_header", "value": "demo"},
			}},
		},
		{
			name:    "malformed operations",
			value:   map[string]interface{}{"operations": "not-an-array"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateParamOverrideSecurity(tt.value)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestApplyParamOverrideRejectsProtectedFieldAtRuntime(t *testing.T) {
	_, err := ApplyParamOverride([]byte(`{"stream":false,"temperature":0.2}`), map[string]interface{}{
		"stream": true,
	}, nil)
	require.Error(t, err)
}

func TestValidateParamOverrideSecurityProtectsModelAtSaveTime(t *testing.T) {
	require.Error(t, ValidateParamOverrideSecurity(map[string]interface{}{"model": "other"}))
	require.NoError(t, validateParamOverrideSecurity(map[string]interface{}{"model": "other"}, false))
}
