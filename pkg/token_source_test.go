package fctl

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

type oauth2OnlyRelyingParty struct {
	tokenTestRelyingParty
}

func (r oauth2OnlyRelyingParty) IsOAuth2Only() bool {
	return true
}

func refreshRelyingParty(t *testing.T, calls *int) oauth2OnlyRelyingParty {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		*calls++
		if req.FormValue("refresh_token") != "refresh-token" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		claims := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil,
			`{"exp":%d,"organization_id":"organization"}`, time.Now().Add(time.Hour).Unix()))
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"access_token":"e30.%s.sig","refresh_token":"rotated","token_type":"Bearer"}`, claims)
	}))
	t.Cleanup(server.Close)

	return oauth2OnlyRelyingParty{tokenTestRelyingParty{
		httpClient: server.Client(),
		oauthConfig: &oauth2.Config{
			ClientID: "fctl",
			Endpoint: oauth2.Endpoint{TokenURL: server.URL},
		},
	}}
}

func TestMembershipTokenSourceRefreshKeepsProfileChanges(t *testing.T) {
	cmd := tokenSourceTestCommand(t, t.Context())
	calls := 0
	source := NewMembershipTokenSource(cmd, refreshRelyingParty(t, &calls), "profile")

	require.NoError(t, WriteProfile(cmd, "profile", Profile{
		MembershipURI:       "https://membership.example.test/api",
		DefaultOrganization: "changed-while-running",
		RootTokens:          &Tokens{Access: accessTokenExpiringAt(time.Now().Add(-time.Hour))},
	}))

	first, err := source.Token()
	require.NoError(t, err)
	second, err := source.Token()
	require.NoError(t, err)
	require.Equal(t, first.AccessToken, second.AccessToken)
	require.Equal(t, 1, calls)

	profile, err := LoadProfile(cmd, "profile")
	require.NoError(t, err)
	require.Equal(t, "changed-while-running", profile.DefaultOrganization)
	require.Equal(t, first.AccessToken, profile.RootTokens.Access.Token)
	require.Equal(t, "rotated", profile.RootTokens.Access.Refresh)
}

func TestOrganizationTokenSourceUsesTokenRotatedByAnotherProcess(t *testing.T) {
	cmd := tokenSourceTestCommand(t, t.Context())
	calls := 0
	source := NewOrganizationTokenSource(cmd, refreshRelyingParty(t, &calls), "profile", "organization").(*storedTokenSource)
	expired := accessTokenExpiringAt(time.Now().Add(-time.Hour))
	source.token = &expired

	rotated := accessTokenExpiringAt(time.Now().Add(time.Hour))
	rotated.Token = "rotated-elsewhere"
	rotated.Claims.OrganizationID = "organization"
	require.NoError(t, WriteOrganizationToken(cmd, "profile", rotated))

	token, err := source.Token()
	require.NoError(t, err)
	require.Equal(t, "rotated-elsewhere", token.AccessToken)
	require.Zero(t, calls)
}

func TestOrganizationTokenSourceRefreshesStoredToken(t *testing.T) {
	cmd := tokenSourceTestCommand(t, t.Context())
	calls := 0
	source := NewOrganizationTokenSource(cmd, refreshRelyingParty(t, &calls), "profile", "organization")

	_, err := source.Token()
	require.True(t, IsInvalidAuthentication(err))

	expired := accessTokenExpiringAt(time.Now().Add(-time.Hour))
	expired.Claims.OrganizationID = "organization"
	require.NoError(t, WriteOrganizationToken(cmd, "profile", expired))

	token, err := source.Token()
	require.NoError(t, err)
	stored, err := ReadOrganizationToken(cmd, "profile", "organization")
	require.NoError(t, err)
	require.Equal(t, token.AccessToken, stored.Token)
	require.Equal(t, "rotated", stored.Refresh)
}
