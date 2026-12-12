package relay

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

func buildPassThroughRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, io.Closer, *types.NewAPIError) {
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil, nil, types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if info == nil || len(info.ParamOverride) == 0 {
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

	overriddenBody, err := relaycommon.ApplyParamOverrideWithRelayInfo(rawBody, info)
	if err != nil {
		return nil, nil, newAPIErrorFromParamOverride(err)
	}
	body, closer, err := relaycommon.NewOutboundJSONBody(overriddenBody)
	if err != nil {
		return nil, nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}
	return body, closer, nil
}
