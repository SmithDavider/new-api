package controller

import (
	"errors"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeMediaInputAPIErrorAndClientErrorTypes(t *testing.T) {
	_, _, _, mediaErr := service.DecodeBase64ImageData("not-base64")
	require.Error(t, mediaErr)
	require.True(t, service.IsMediaInputError(mediaErr))

	original := types.NewError(mediaErr, types.ErrorCodeConvertRequestFailed)
	normalized := normalizeMediaInputAPIError(original)
	require.NotNil(t, normalized)
	assert.Equal(t, http.StatusBadRequest, normalized.StatusCode)
	assert.True(t, types.IsSkipRetryError(normalized))
	assert.True(t, service.IsMediaInputError(normalized))
	assert.Equal(t, types.ErrorCodeConvertRequestFailed, normalized.GetErrorCode())

	openAIErr := openAIErrorForClient(normalized, true)
	assert.Equal(t, "invalid_request_error", openAIErr.Type)
	claudeErr := claudeErrorForClient(normalized, true)
	assert.Equal(t, "invalid_request_error", claudeErr.Type)

	nonMedia := types.NewError(errors.New("upstream failed"), types.ErrorCodeBadResponse)
	assert.Same(t, nonMedia, normalizeMediaInputAPIError(nonMedia))
	assert.Equal(t, http.StatusInternalServerError, nonMedia.StatusCode)
	assert.False(t, types.IsSkipRetryError(nonMedia))
	assert.NotEqual(t, "invalid_request_error", openAIErrorForClient(nonMedia, false).Type)
	assert.Nil(t, normalizeMediaInputAPIError(nil))
}
