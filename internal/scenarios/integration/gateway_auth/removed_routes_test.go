package gateway_auth

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInternalOperationsHaveNoHTTPRoute(t *testing.T) {
	t.Parallel()
	tc := NewTestContext()

	for _, path := range []string{"/v1/users", "/v1/users/", "/v1/notification/send"} {
		t.Run(path, func(t *testing.T) {
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, tc.APIClient.BaseURL+path, nil)
			require.NoError(t, err)
			response, err := tc.APIClient.HTTPClient.Do(request)
			require.NoError(t, err)
			defer response.Body.Close()
			require.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, response.StatusCode)
		})
	}
}
