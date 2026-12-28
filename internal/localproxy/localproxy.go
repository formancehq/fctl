// Package localproxy runs the local HTTP servers that authenticate requests to Formance APIs.
package localproxy

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

const (
	PortFlag           = "port"
	AllowedOriginsFlag = "allowed-origins"
)

// corsMiddleware creates a CORS middleware that handles preflight requests and adds CORS headers
func corsMiddleware(allowedOrigins []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")

		// Check if origin is allowed
		originAllowed := false
		allowWildcard := false
		for _, allowedOrigin := range allowedOrigins {
			if allowedOrigin == "*" {
				originAllowed = true
				allowWildcard = true
				break
			} else if allowedOrigin == origin {
				originAllowed = true
				break
			}
		}

		// Set CORS headers only for allowed origins
		if originAllowed {
			if allowWildcard {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else if origin != "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}

			// TODO: forward services provided headers
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, PATCH, OPTIONS")
			w.Header().Set("Access-Control-Expose-Headers", "Count")
			w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-CSRF-Token, X-Requested-With")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Max-Age", "86400") // 24 hours
		}

		// Handle preflight requests
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// NewHandler creates a reverse proxy to target. The transport authenticates the requests.
func NewHandler(cmd *cobra.Command, target *url.URL, transport http.RoundTripper, allowedOrigins []string) http.Handler {
	// Only show CORS info if origins are specified
	if len(allowedOrigins) > 0 {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "CORS enabled - Allowed Origins: %s\r\n", strings.Join(allowedOrigins, ", "))
	} else {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "CORS disabled\r\n")
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = transport

	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		sourceURL := &url.URL{
			Path:     req.URL.Path,
			RawQuery: req.URL.RawQuery,
		}

		originalDirector(req)
		req.Host = target.Host

		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%s] Proxying %s %s to %s\r\n",
			time.Now().Format(time.RFC3339),
			req.Method,
			sourceURL.String(),
			req.URL.String())
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "[%s] ERROR proxying request to %s: %v\r\n",
			time.Now().Format(time.RFC3339),
			r.URL.String(),
			err)

		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, fmt.Sprintf("Proxy Error: %v\nTarget URL: %s", err, r.URL.String()))
	}

	// Clear any CORS headers from upstream to prevent conflicts with our CORS middleware
	// TODO: forward services provided headers
	proxy.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Del("Access-Control-Allow-Origin")
		resp.Header.Del("Access-Control-Allow-Methods")
		resp.Header.Del("Access-Control-Allow-Headers")
		resp.Header.Del("Access-Control-Allow-Credentials")
		resp.Header.Del("Access-Control-Max-Age")
		resp.Header.Del("Access-Control-Expose-Headers")
		resp.Header.Del("Access-Control-Request-Method")
		resp.Header.Del("Access-Control-Request-Headers")

		return nil
	}

	// Only wrap with CORS middleware if origins are specified
	if len(allowedOrigins) > 0 {
		return corsMiddleware(allowedOrigins, proxy)
	}

	return proxy
}

// Serve runs handler on host and port until the process receives an interrupt or termination signal.
// An empty host listens on all interfaces.
func Serve(cmd *cobra.Command, host string, port int, target *url.URL, handler http.Handler) error {
	addr := net.JoinHostPort(host, fmt.Sprint(port))
	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	// Create error channel to handle server errors from the main goroutine
	serverErrors := make(chan error, 1)

	go func() {
		fmt.Fprintf(cmd.OutOrStdout(), "Starting proxy server at http://localhost:%d -> %s\r\n", port, target)
		fmt.Fprintf(cmd.OutOrStdout(), "Press Ctrl+C to stop the server\r\n")

		// Check if port is available before starting the server
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			serverErrors <- fmt.Errorf("port %d is already in use or unavailable: %w", port, err)
			return
		}

		// Use the existing listener instead of closing it and calling ListenAndServe
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			serverErrors <- err
		}
	}()

	// Handle either server error or stop signal
	select {
	case err := <-serverErrors:
		fmt.Fprintf(cmd.ErrOrStderr(), "Server error: %v\r\n", err)
		return err
	case <-stop:
		fmt.Fprintf(cmd.OutOrStdout(), "\r\nShutting down server...\r\n")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Error during server shutdown: %v\r\n", err)
	} else {
		fmt.Fprintf(cmd.OutOrStdout(), "Server stopped successfully\r\n")
	}

	return nil
}
