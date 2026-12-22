package cloud

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/oauth2"

	"github.com/formancehq/fctl/v3/internal/localproxy"
	fctl "github.com/formancehq/fctl/v3/pkg"
)

type ProxyStore struct{}

type ProxyController struct {
	store *ProxyStore
}

var _ fctl.Controller[*ProxyStore] = (*ProxyController)(nil)

func NewProxyController() *ProxyController {
	return &ProxyController{
		store: &ProxyStore{},
	}
}

func NewProxyCommand() *cobra.Command {
	return fctl.NewMembershipCommand("proxy",
		fctl.WithShortDescription("Start a local proxy server to access the Membership API with authentication"),
		fctl.WithDescription("Start a local proxy server that adds authentication headers to requests to the Membership API"),
		fctl.WithArgs(cobra.NoArgs),
		fctl.WithIntFlag(localproxy.PortFlag, 55002, "Port to use for the local proxy server"),
		fctl.WithStringSliceFlag(localproxy.AllowedOriginsFlag, []string{}, "Allowed origins for CORS (comma-separated). If not specified, CORS is disabled."),
		fctl.WithController(NewProxyController()),
	)
}

func (c *ProxyController) GetStore() *ProxyStore {
	return c.store
}

func (c *ProxyController) Run(cmd *cobra.Command, _ []string) (fctl.Renderable, error) {
	_, profile, profileName, relyingParty, err := fctl.LoadAndAuthenticateCurrentProfile(cmd)
	if err != nil {
		return nil, err
	}

	organizationID, err := fctl.ResolveOrganizationID(cmd, *profile)
	if err != nil {
		return nil, err
	}

	membershipURL, err := url.Parse(profile.GetMembershipURI())
	if err != nil {
		return nil, fmt.Errorf("error parsing membership URL: %w", err)
	}

	// Authenticate before serving: the device flow needs the terminal.
	dialog := fctl.NewPTermDialog()
	if _, err := fctl.EnsureMembershipAccess(cmd, relyingParty, dialog, profileName, *profile); err != nil {
		return nil, err
	}
	if _, err := fctl.EnsureOrganizationAccess(cmd, relyingParty, dialog, profileName, *profile, organizationID); err != nil {
		return nil, err
	}

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Target Membership URL: %s\r\n", membershipURL)
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Organization: %s\r\n", organizationID)

	allowedOrigins := fctl.GetStringSlice(cmd, localproxy.AllowedOriginsFlag)
	handler, err := rejectCrossOriginWrites(allowedOrigins, localproxy.NewHandler(
		cmd,
		membershipURL,
		newMembershipTransport(
			fctl.GetHttpClient(cmd).Transport,
			membershipURL,
			organizationID,
			fctl.NewMembershipTokenSource(cmd, relyingParty, profileName),
			fctl.NewOrganizationTokenSource(cmd, relyingParty, profileName, organizationID),
		),
		allowedOrigins,
	))
	if err != nil {
		return nil, err
	}

	if err := localproxy.Serve(cmd, "127.0.0.1", fctl.GetInt(cmd, localproxy.PortFlag), membershipURL, handler); err != nil {
		return nil, err
	}

	return c, nil
}

func (c *ProxyController) Render(_ *cobra.Command, _ []string) error {
	return nil
}

// newMembershipTransport sends the organization token to the routes of the organization,
// and the membership token to all other routes.
func newMembershipTransport(
	base http.RoundTripper,
	membershipURL *url.URL,
	organizationID string,
	membershipTokens, organizationTokens oauth2.TokenSource,
) http.RoundTripper {
	membership := &oauth2.Transport{Base: base, Source: membershipTokens}
	organization := &oauth2.Transport{Base: base, Source: organizationTokens}
	organizationPath := membershipURL.JoinPath("organizations", organizationID).Path

	return fctl.RoundTripperFn(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == organizationPath || strings.HasPrefix(req.URL.Path, organizationPath+"/") {
			return organization.RoundTrip(req)
		}
		return membership.RoundTrip(req)
	})
}

// rejectCrossOriginWrites stops web pages from using the credentials of the proxy:
// a browser sends a simple POST request without a CORS preflight.
func rejectCrossOriginWrites(allowedOrigins []string, next http.Handler) (http.Handler, error) {
	if slices.Contains(allowedOrigins, "*") {
		return next, nil
	}

	protection := http.NewCrossOriginProtection()
	for _, origin := range allowedOrigins {
		if err := protection.AddTrustedOrigin(origin); err != nil {
			return nil, fmt.Errorf("invalid --%s value: %w", localproxy.AllowedOriginsFlag, err)
		}
	}

	return protection.Handler(next), nil
}
