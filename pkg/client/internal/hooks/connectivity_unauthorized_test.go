package hooks

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/formancehq/fctl/v3/pkg/client/pkg/models/sdkerrors"
)

func TestConnectivityUnauthorizedHookPreservesLegacyResponse(t *testing.T) {
	for label, base := range map[string]string{
		"root":  "https://stack.example.test",
		"proxy": "https://stack.example.test/proxy/",
	} {
		t.Run(label, func(t *testing.T) {
			ctx := HookContext{BaseURL: base}
			hook := connectivityUnauthorizedHook{}
			for _, check := range []struct {
				name string
				run  func(*http.Response) (*http.Response, error)
			}{
				{
					name: "after error",
					run: func(response *http.Response) (*http.Response, error) {
						return hook.AfterError(AfterErrorContext{HookContext: ctx}, response, nil)
					},
				},
				{
					name: "after success",
					run: func(response *http.Response) (*http.Response, error) {
						return hook.AfterSuccess(AfterSuccessContext{HookContext: ctx}, response)
					},
				},
			} {
				t.Run(check.name, func(t *testing.T) {
					request, err := http.NewRequest(http.MethodGet, strings.TrimSuffix(base, "/")+"/api/connectivity/connectors", nil)
					if err != nil {
						t.Fatal(err)
					}
					resp := &http.Response{
						Request:       request,
						StatusCode:    http.StatusUnauthorized,
						ContentLength: -1,
						Body:          io.NopCloser(strings.NewReader("")),
						Header:        http.Header{"Content-Type": {"application/json"}},
					}
					result, err := check.run(resp)
					var apiErr *sdkerrors.SDKError
					if result != nil || !errors.As(err, &apiErr) {
						t.Fatalf("got response %v and error %v, want SDKError", result, err)
					}
					if apiErr.StatusCode != http.StatusUnauthorized || apiErr.Body != "" || apiErr.RawResponse != resp {
						t.Fatalf("unexpected SDK error: %+v", apiErr)
					}
					if resp.Header.Get("Content-Type") != "application/json" || resp.Body != http.NoBody {
						t.Fatalf("unexpected response headers or body: %+v", resp)
					}
				})
			}
		})
	}
}

func TestConnectivityUnauthorizedHookLeavesOtherResponsesReadable(t *testing.T) {
	const base = "https://stack.example.test/proxy/"
	hook := connectivityUnauthorizedHook{}
	for _, sample := range []struct {
		name string
		url  string
		body string
	}{
		{
			name: "Connectivity JSON",
			url:  base + "api/connectivity/connectors",
			body: `{"errorCode":"unauthorized","errorMessage":"not authorized"}`,
		},
		{
			name: "other module",
			url:  base + "api/ledger/connectors",
		},
		{
			name: "unrelated path containing Connectivity",
			url:  base + "api/ledger/api/connectivity/connectors",
		},
		{
			name: "redirect to an unrelated host",
			url:  "https://other.example.test/proxy/api/connectivity/connectors",
		},
	} {
		t.Run(sample.name, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodGet, sample.url, nil)
			if err != nil {
				t.Fatal(err)
			}
			response := &http.Response{
				Request:       request,
				StatusCode:    http.StatusUnauthorized,
				ContentLength: -1,
				Body:          io.NopCloser(strings.NewReader(sample.body)),
			}
			result, err := hook.AfterSuccess(AfterSuccessContext{HookContext: HookContext{BaseURL: base}}, response)
			if err != nil {
				t.Fatal(err)
			}
			if result != response {
				t.Fatal("expected the original response")
			}
			body, err := io.ReadAll(result.Body)
			if err != nil {
				t.Fatal(err)
			}
			if string(body) != sample.body {
				t.Fatalf("got body %q, want %q", body, sample.body)
			}
			if err := result.Body.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestConnectivityUnauthorizedHookPreservesReadError(t *testing.T) {
	const base = "https://stack.example.test"
	request, err := http.NewRequest(http.MethodGet, base+"/api/connectivity/connectors", nil)
	if err != nil {
		t.Fatal(err)
	}
	response := &http.Response{
		Request:       request,
		StatusCode:    http.StatusUnauthorized,
		ContentLength: -1,
		Body:          io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF)),
	}

	result, err := preserveEmptyConnectivityUnauthorized(base, response)
	if result != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("got response %v and error %v, want unexpected EOF", result, err)
	}
}
