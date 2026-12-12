package service

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBillingSessionWithoutSelfUseModeRejectsZeroBalance(t *testing.T) {
	truncate(t)
	t.Cleanup(func() {
		operation_setting.SelfUseModeEnabled = false
	})

	const userID = 810
	seedUser(t, userID, 0)
	relayInfo := &relaycommon.RelayInfo{UserId: userID}
	ginContext, _ := gin.CreateTestContext(httptest.NewRecorder())

	session, apiErr := NewBillingSession(ginContext, relayInfo, 1_000)

	require.Nil(t, session)
	require.NotNil(t, apiErr)
	assert.True(t, strings.Contains(apiErr.Error(), "用户额度不足"))
}

func TestNewBillingSessionInSelfUseModeMetersWithoutLimits(t *testing.T) {
	truncate(t)
	operation_setting.SelfUseModeEnabled = true
	t.Cleanup(func() {
		operation_setting.SelfUseModeEnabled = false
	})

	const userID = 811
	const tokenID = 812
	seedUser(t, userID, 0)
	seedToken(t, tokenID, userID, "sk-metering-token", 7)
	relayInfo := &relaycommon.RelayInfo{
		UserId:         userID,
		TokenId:        tokenID,
		TokenKey:       "sk-metering-token",
		TokenUnlimited: true,
	}
	ginContext, _ := gin.CreateTestContext(httptest.NewRecorder())

	session, apiErr := NewBillingSession(ginContext, relayInfo, 50_000)
	require.Nil(t, apiErr)
	require.NotNil(t, session)
	assert.Equal(t, BillingSourceMetering, relayInfo.BillingSource)
	assert.Equal(t, 0, session.GetPreConsumedQuota())

	userQuota, err := model.GetUserQuota(userID, false)
	require.NoError(t, err)
	assert.Equal(t, 0, userQuota)

	require.NoError(t, session.Reserve(90_000))
	require.NoError(t, session.Settle(123_456))

	userQuota, err = model.GetUserQuota(userID, false)
	require.NoError(t, err)
	assert.Equal(t, 0, userQuota)

	token, err := model.GetTokenById(tokenID)
	require.NoError(t, err)
	assert.Equal(t, 7, token.RemainQuota)
}
