package relay

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/relayconvert"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

func buildPassThroughRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, io.Closer, *types.NewAPIError) {
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil, nil, types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if info == nil {
		return common.NewReplayableBodyReader(storage), nil, nil
	}

	normalizeResponses := info.RelayMode == relayconstant.RelayModeResponses
	if len(info.ParamOverride) == 0 && !normalizeResponses {
		return common.NewReplayableBodyReader(storage), nil, nil
	}

	rawBody, err := storage.Bytes()
	if err != nil {
		return nil, nil, types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if !json.Valid(rawBody) {
		logger.LogDebug(c, "pass-through request body is not JSON; skipping body override")
		return common.NewReplayableBodyReader(storage), nil, nil
	}

	// Pass-through channels keep the client body verbatim, but strict Responses
	// gateways reject tool payloads (input[n].output / arguments) when they are
	// objects instead of strings or content-part arrays. Normalise those shapes
	// even on this path; the rewrite only serialises values and keeps the data.
	if normalizeResponses {
		if normalizedBody, changed := relayconvert.NormalizeResponsesBody(rawBody); changed {
			rawBody = normalizedBody
		}
	}

	if len(info.ParamOverride) > 0 {
		overriddenBody, err := relaycommon.ApplyParamOverrideWithRelayInfo(rawBody, info)
		if err != nil {
			return nil, nil, newAPIErrorFromParamOverride(err)
		}
		rawBody = overriddenBody
	}

	body, closer, err := relaycommon.NewOutboundJSONBody(rawBody)
	if err != nil {
		return nil, nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}
	return body, closer, nil
}
