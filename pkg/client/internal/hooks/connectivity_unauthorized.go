package hooks

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/formancehq/fctl/v3/pkg/client/pkg/models/sdkerrors"
)

type connectivityUnauthorizedHook struct{}

func (connectivityUnauthorizedHook) AfterSuccess(ctx AfterSuccessContext, response *http.Response) (*http.Response, error) {
	return preserveEmptyConnectivityUnauthorized(ctx.BaseURL, response)
}

func (connectivityUnauthorizedHook) AfterError(ctx AfterErrorContext, response *http.Response, err error) (*http.Response, error) {
	if err != nil {
		return response, err
	}
	return preserveEmptyConnectivityUnauthorized(ctx.BaseURL, response)
}

type bufferedResponseBody struct {
	io.Reader
	io.Closer
}

func preserveEmptyConnectivityUnauthorized(baseURL string, response *http.Response) (*http.Response, error) {
	if response == nil || response.StatusCode != http.StatusUnauthorized ||
		response.ContentLength > 0 || response.Request == nil || response.Request.URL == nil {
		return response, nil
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return response, nil
	}
	target := response.Request.URL
	if target.Scheme != base.Scheme || target.Host != base.Host ||
		!strings.HasPrefix(target.EscapedPath(), strings.TrimRight(base.EscapedPath(), "/")+"/api/connectivity/") {
		return response, nil
	}

	// Older Connectivity servers answer 401 with zero bytes, even with a JSON
	// content type. Peek before the generated default response tries to decode.
	if response.Body != nil && response.Body != http.NoBody {
		reader := bufio.NewReaderSize(response.Body, 1)
		_, err := reader.Peek(1)
		if err == nil {
			response.Body = bufferedResponseBody{Reader: reader, Closer: response.Body}
			return response, nil
		}
		_ = response.Body.Close()
		if err != io.EOF {
			return nil, fmt.Errorf("reading Connectivity 401 response: %w", err)
		}
	}

	response.Body = http.NoBody
	return nil, sdkerrors.NewSDKError("API error occurred", response.StatusCode, "", response)
}
