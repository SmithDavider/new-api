package controller

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/model"
	relaychannel "github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

func validateChannelRequestOverrides(channel *model.Channel) error {
	if channel == nil {
		return nil
	}

	paramOverride, err := parseChannelOverrideObject(channel.ParamOverride, "param_override")
	if err != nil {
		return err
	}
	if err := relaycommon.ValidateParamOverrideSecurity(paramOverride); err != nil {
		return fmt.Errorf("param_override: %w", err)
	}

	headerOverride, err := parseChannelOverrideObject(channel.HeaderOverride, "header_override")
	if err != nil {
		return err
	}
	if err := relaychannel.ValidateHeaderOverrideMap(headerOverride); err != nil {
		return fmt.Errorf("header_override: %w", err)
	}
	return nil
}

func parseChannelOverrideObject(raw *string, field string) (map[string]interface{}, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return map[string]interface{}{}, nil
	}
	var value interface{}
	if err := json.Unmarshal([]byte(*raw), &value); err != nil {
		return nil, fmt.Errorf("%s must be a JSON object: %w", field, err)
	}
	object, ok := value.(map[string]interface{})
	if !ok || object == nil {
		return nil, fmt.Errorf("%s must be a JSON object", field)
	}
	return object, nil
}
