package gateway_notification

import (
	"testing"

	"github.com/Soloda1/pinstack-system-tests/internal/fixtures"
	"github.com/soloda1/pinstack-proto-definitions/custom_errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetUnreadCountSuccess(t *testing.T) {
	t.Parallel()
	tc := NewTestContext()
	defer tc.Cleanup()

	recipientToken, recipientID, teardown := setupTestUser(t, tc)
	defer teardown()

	tc.APIClient.SetToken(recipientToken)
	countResp, err := tc.NotificationClient.GetUnreadCount(recipientID)
	require.NoError(t, err, "Failed to get initial unread count")
	assert.Equal(t, 0, countResp.Count, "Initial unread count should be 0")

	notificationCount := 3

	for i := 0; i < notificationCount; i++ {
		tc.seedNotification(t, recipientID, recipientToken)
	}

	tc.APIClient.SetToken(recipientToken)
	countResp, err = tc.NotificationClient.GetUnreadCount(recipientID)
	require.NoError(t, err, "Failed to get unread count after seeding notifications")
	assert.Equal(t, notificationCount, countResp.Count, "Unread count should match sent notifications")

	log.Info("Successfully verified unread count", "expected", notificationCount, "actual", countResp.Count)
}

func TestGetUnreadCountAfterReadingNotifications(t *testing.T) {
	t.Parallel()
	tc := NewTestContext()
	defer tc.Cleanup()

	recipientToken, recipientID, teardown := setupTestUser(t, tc)
	defer teardown()

	notificationCount := 3
	var sentNotificationIDs []int64

	for i := 0; i < notificationCount; i++ {
		notificationID := tc.seedNotification(t, recipientID, recipientToken)
		sentNotificationIDs = append(sentNotificationIDs, notificationID)
	}

	tc.APIClient.SetToken(recipientToken)
	countResp, err := tc.NotificationClient.GetUnreadCount(recipientID)
	require.NoError(t, err, "Failed to get initial unread count")
	assert.Equal(t, notificationCount, countResp.Count, "Initial unread count should match sent notifications")

	_, err = tc.NotificationClient.ReadNotification(sentNotificationIDs[0])
	require.NoError(t, err, "Failed to mark notification as read")

	countResp, err = tc.NotificationClient.GetUnreadCount(recipientID)
	require.NoError(t, err, "Failed to get unread count after reading one notification")
	assert.Equal(t, notificationCount-1, countResp.Count, "Unread count should decrease by 1")

	_, err = tc.NotificationClient.ReadAllUserNotifications(recipientID)
	require.NoError(t, err, "Failed to mark all notifications as read")

	countResp, err = tc.NotificationClient.GetUnreadCount(recipientID)
	require.NoError(t, err, "Failed to get unread count after reading all notifications")
	assert.Equal(t, 0, countResp.Count, "Unread count should be 0 after reading all")

	log.Info("Successfully verified unread count changes after reading notifications")
}

func TestGetUnreadCountUnauthorized(t *testing.T) {
	t.Parallel()
	tc := NewTestContext()
	defer tc.Cleanup()

	_, recipientID, teardown := setupTestUser(t, tc)
	defer teardown()

	tc.APIClient.SetToken("")

	countResp, err := tc.NotificationClient.GetUnreadCount(recipientID)

	require.Error(t, err, "Should fail without authentication")
	assert.Contains(t, err.Error(), custom_errors.ErrUnauthenticated.Error(), "Error should be unauthenticated")
	assert.Nil(t, countResp, "Response should be nil on error")

	log.Info("Correctly rejected unauthorized request for unread count", "user_id", recipientID)
}

func TestGetUnreadCountOwnUserID(t *testing.T) {
	t.Parallel()
	tc := NewTestContext()
	defer tc.Cleanup()

	registerReq := fixtures.GenerateRegisterRequest()
	tokens, err := tc.AuthClient.Register(*registerReq)
	require.NoError(t, err, "Failed to register user")

	user, err := tc.UserClient.GetUserByUsername(registerReq.Username)
	require.NoError(t, err, "Failed to get user info")

	tc.TrackUserForCleanup(user.ID, user.Username, tokens.AccessToken)

	tc.APIClient.SetToken(tokens.AccessToken)

	countResp, err := tc.NotificationClient.GetUnreadCount(user.ID)

	require.NoError(t, err, "User should be able to get their own unread count")
	require.NotNil(t, countResp, "Response should not be nil")
	assert.GreaterOrEqual(t, countResp.Count, 0, "Unread count should be non-negative")

	log.Info("Successfully retrieved own unread count", "user_id", user.ID, "count", countResp.Count)
}
