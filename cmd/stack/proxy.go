package stack

import (
	"fmt"
	"net/url"

	"github.com/spf13/cobra"
	"golang.org/x/oauth2"

	"github.com/formancehq/fctl/v3/internal/localproxy"
	fctl "github.com/formancehq/fctl/v3/pkg"
)

type ProxyStore struct {
}

type ProxyController struct {
	store *ProxyStore
}

var _ fctl.Controller[*ProxyStore] = (*ProxyController)(nil)

func NewDefaultStackProxyStore() *ProxyStore {
	return &ProxyStore{}
}

func NewStackProxyController() *ProxyController {
	return &ProxyController{
		store: NewDefaultStackProxyStore(),
	}
}

func NewProxyCommand() *cobra.Command {
	cmd := fctl.NewStackCommand("proxy",
		fctl.WithShortDescription("Start a local proxy server to access the stack with authentication"),
		fctl.WithDescription("Start a local proxy server that adds authentication headers to requests to the stack"),
		fctl.WithIntFlag(localproxy.PortFlag, 55001, "Port to use for the local proxy server"),
		fctl.WithStringSliceFlag(localproxy.AllowedOriginsFlag, []string{}, "Allowed origins for CORS (comma-separated). If not specified, CORS is disabled."),
		fctl.WithController(NewStackProxyController()),
	)

	return cmd
}

func (c *ProxyController) GetStore() *ProxyStore {
	return c.store
}

func (c *ProxyController) Run(cmd *cobra.Command, _ []string) (fctl.Renderable, error) {

	_, profile, profileName, relyingParty, err := fctl.LoadAndAuthenticateCurrentProfile(cmd)
	if err != nil {
		return nil, err
	}

	organizationID, stackID, err := fctl.ResolveStackID(cmd, *profile)
	if err != nil {
		return nil, err
	}

	stackToken, stackAccess, err := fctl.EnsureStackAccess(cmd, relyingParty, fctl.NewPTermDialog(), profileName, *profile, organizationID, stackID)
	if err != nil {
		return nil, err
	}

	stackBaseURL, err := url.Parse(stackAccess.URI)
	if err != nil {
		return nil, fmt.Errorf("error parsing stack URL: %v", err)
	}

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Target Stack URL: %s\r\n", stackBaseURL.String())

	transport := &oauth2.Transport{
		Base: fctl.GetHttpClient(cmd).Transport,
		Source: fctl.NewStackTokenSource(
			*stackToken,
			stackAccess,
			relyingParty,
			func(newToken fctl.AccessToken) error {
				return fctl.WriteStackToken(cmd, profileName, stackID, newToken)
			},
			cmd,
			profileName,
			organizationID,
			stackID,
		),
	}

	handler := localproxy.NewHandler(cmd, stackBaseURL, transport, fctl.GetStringSlice(cmd, localproxy.AllowedOriginsFlag))
	if err := localproxy.Serve(cmd, "", fctl.GetInt(cmd, localproxy.PortFlag), stackBaseURL, handler); err != nil {
		return nil, err
	}

	// Create a dummy renderable to avoid nil pointer dereference
	return &EmptyRenderable{}, nil
}

// EmptyRenderable is a dummy implementation of the Renderable interface
type EmptyRenderable struct{}

func (r *EmptyRenderable) Render(cmd *cobra.Command, args []string) error {
	return nil
}
