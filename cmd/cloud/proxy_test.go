package cloud

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/formancehq/fctl/v3/internal/localproxy"
)

func newTestProxy(t *testing.T, allowedOrigins ...string) http.Handler {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
	}))
	t.Cleanup(upstream.Close)

	target, err := url.Parse(upstream.URL + "/api")
	require.NoError(t, err)

	cmd := &cobra.Command{}
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	handler, err := rejectCrossOriginWrites(allowedOrigins, localproxy.NewHandler(cmd, target, newMembershipTransport(
		http.DefaultTransport,
		target,
		"org1",
		oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "membership"}),
		oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "organization"}),
	), allowedOrigins))
	require.NoError(t, err)
	return handler
}

func TestProxySelectsTokenByRoute(t *testing.T) {
	handler := newTestProxy(t)

	for path, token := range map[string]string{
		"/me":                             "membership",
		"/organizations":                  "membership",
		"/organizations/org1":             "organization",
		"/organizations/org1/stacks?a=b":  "organization",
		"/organizations/org10/stacks":     "membership",
		"/organizations/other/users/org1": "membership",
	} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Authorization", "Bearer from-client")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)
			require.Equal(t, "GET /api"+path+" Bearer "+token, rec.Body.String())
		})
	}
}

func TestProxyRejectsCrossOriginWrites(t *testing.T) {
	const origin = "http://localhost:3000"

	for name, tc := range map[string]struct {
		allowedOrigins []string
		origin         string
		status         int
	}{
		"no origin":      {status: http.StatusOK},
		"unknown origin": {origin: "https://evil.example", status: http.StatusForbidden},
		"other origin":   {allowedOrigins: []string{origin}, origin: "https://evil.example", status: http.StatusForbidden},
		"allowed origin": {allowedOrigins: []string{origin}, origin: origin, status: http.StatusOK},
		"wildcard":       {allowedOrigins: []string{"*"}, origin: origin, status: http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/organizations/org1/invitations", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			newTestProxy(t, tc.allowedOrigins...).ServeHTTP(rec, req)
			require.Equal(t, tc.status, rec.Code)
		})
	}
}

func TestProxyRejectsInvalidAllowedOrigin(t *testing.T) {
	_, err := rejectCrossOriginWrites([]string{"localhost:3000"}, http.NotFoundHandler())
	require.ErrorContains(t, err, "--allowed-origins")
}
