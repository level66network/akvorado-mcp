package app

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/akvorado"
	"github.com/level66network/akvorado-mcp/internal/guard"
	"github.com/level66network/akvorado-mcp/internal/tools"
)

const (
	// MaxConcurrentCalls bounds the requests served on /mcp at once.
	MaxConcurrentCalls = 32
	maxRequestBytes    = 1 << 20
	headerTimeout      = 10 * time.Second
	// readTimeout covers a whole request. It does not limit how long the
	// answer may take.
	readTimeout = 30 * time.Second
	idleTimeout = 2 * time.Minute
	// writeTimeout bounds the answer to a request: reading it, the call and
	// some time to deliver the result.
	writeTimeout    = readTimeout + callTimeout + 30*time.Second
	shutdownTimeout = 10 * time.Second
)

// NewServer builds the MCP server for the configured Akvorado instance.
func NewServer(cfg Config, version string) (*mcp.Server, error) {
	client, err := akvorado.New(akvorado.Options{BaseURL: cfg.URL, Headers: cfg.Headers})
	if err != nil {
		return nil, err
	}
	server := mcp.NewServer(
		&mcp.Implementation{Name: "akvorado-mcp", Version: version},
		&mcp.ServerOptions{Instructions: tools.Instructions},
	)
	server.AddReceivingMiddleware(logToolCalls, recoverPanics, limitDuration)
	tools.Register(server, guard.New(client, cfg.Limits), tools.Options{
		Now: time.Now, NetworkContext: cfg.NetworkContext, DisableCharts: cfg.DisableCharts,
		MaxRange: cfg.Limits.MaxRange,
	})
	return server, nil
}

// Handler serves MCP on /mcp and a health check on /healthz. A non-empty token
// is required as a bearer token on /mcp.
func Handler(server *mcp.Server, token string) http.Handler {
	var endpoint http.Handler = mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, MaxRequestBodyBytes: maxRequestBytes},
	)
	endpoint = refuseBatches(endpoint)
	endpoint = passRequestContext(limitConcurrency(MaxConcurrentCalls, endpoint))
	if token != "" {
		endpoint = requireToken(token, endpoint)
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", http.NewCrossOriginProtection().Handler(endpoint))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

func requireToken(token string, next http.Handler) http.Handler {
	// Comparing digests keeps the comparison constant-time whatever the length.
	want := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The name of the scheme is not case-sensitive, the token is.
		scheme, given, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		got := sha256.Sum256([]byte(given))
		if !strings.EqualFold(scheme, "Bearer") || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			slog.Warn("unauthorized request", "remote", r.RemoteAddr)
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newHTTPServer(address string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: headerTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// Run serves until the context is cancelled or the stdio client disconnects.
func Run(ctx context.Context, cfg Config, version string) error {
	server, err := NewServer(cfg, version)
	if err != nil {
		return err
	}
	if cfg.Listen == "" {
		return server.Run(ctx, &mcp.StdioTransport{})
	}
	httpServer := newHTTPServer(cfg.Listen, Handler(server, cfg.Token))
	stopped := make(chan error, 1)
	go func() { stopped <- httpServer.ListenAndServe() }()
	slog.Info("listening", "address", cfg.Listen, "authentication", cfg.Token != "")
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return httpServer.Shutdown(shutdown)
}
