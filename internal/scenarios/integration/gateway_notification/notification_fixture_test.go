package gateway_notification

import (
	"context"
	"net"
	"strconv"
	"testing"

	"github.com/Soloda1/pinstack-system-tests/internal/fixtures"
	pb "github.com/soloda1/pinstack-proto-definitions/gen/go/pinstack-proto-definitions/notification/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func setupNotification(t *testing.T, tc *TestContext) (int64, string, int64, func()) {
	t.Helper()

	token, userID, teardown := setupTestUser(t, tc)
	notificationID := tc.seedNotification(t, userID, token)
	return userID, token, notificationID, teardown
}

// seedNotification prepares data through the internal service. The test itself uses HTTP.
func (tc *TestContext) seedNotification(t *testing.T, userID int64, token string) int64 {
	t.Helper()

	service := cfg.Services.NotificationService
	address := net.JoinHostPort(service.Address, strconv.Itoa(service.Port))
	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDisableServiceConfig(),
	)
	require.NoError(t, err)
	defer conn.Close()

	ctx, cancel := context.WithTimeout(t.Context(), cfg.API.Timeout)
	defer cancel()
	response, err := pb.NewNotificationServiceClient(conn).SendNotification(ctx, &pb.SendNotificationRequest{
		UserId:  userID,
		Type:    fixtures.NotificationTypeSystem,
		Payload: []byte(`{"source":"gateway_notification_test"}`),
	})
	require.NoError(t, err, "seed notification through Notification Service")
	require.Positive(t, response.NotificationId)
	tc.TrackNotificationForCleanup(response.NotificationId, userID, token)
	return response.NotificationId
}
