package app

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/akvorado-mcp/internal/tools"
)

const (
	// callTimeout bounds one request, including the time its queries wait their turn.
	callTimeout       = 2 * time.Minute
	retryAfterSeconds = "5"
)

// recoverPanics keeps one failing call from ending the process.
func recoverPanics(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (result mcp.Result, err error) {
		defer func() {
			if cause := recover(); cause != nil {
				slog.Error("panic", "method", method, "cause", cause, "stack", string(debug.Stack()))
				result, err = nil, tools.ErrInternal
			}
		}()
		return next(ctx, method, request)
	}
}

// limitDuration gives up a call after callTimeout, and when the HTTP request
// that carries it ends.
func limitDuration(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		if carrier, ok := ctx.Value(requestContextKey{}).(context.Context); ok {
			stop := context.AfterFunc(carrier, cancel)
			defer stop()
		}
		return next(ctx, method, request)
	}
}

type requestContextKey struct{}

// passRequestContext hands the context of the HTTP request to limitDuration. The
// MCP library keeps its values but not its cancellation, so a call would
// otherwise run on after its client has gone.
func passRequestContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestContextKey{}, r.Context())))
	})
}

// limitConcurrency refuses requests while as many as the limit are being served.
func limitConcurrency(limit int, next http.Handler) http.Handler {
	slots := make(chan struct{}, limit)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			next.ServeHTTP(w, r)
		default:
			slog.Warn("too many requests at once", "remote", r.RemoteAddr)
			w.Header().Set("Retry-After", retryAfterSeconds)
			http.Error(w, "too many requests at once", http.StatusServiceUnavailable)
		}
	})
}

// refuseBatches rejects JSON-RPC batches, with which a single request could
// start any number of calls at once. Current MCP has no batches.
func refuseBatches(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			body := bufio.NewReader(http.MaxBytesReader(w, r.Body, maxRequestBytes))
			if first, err := firstByte(body); err == nil && first == '[' {
				http.Error(w, "JSON-RPC batches are not supported", http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(body)
		}
		next.ServeHTTP(w, r)
	})
}

// firstByte returns the first byte that is not JSON white space, leaving it unread.
func firstByte(body *bufio.Reader) (byte, error) {
	for {
		next, err := body.Peek(1)
		if err != nil {
			return 0, err
		}
		switch next[0] {
		case ' ', '\t', '\r', '\n':
			_, _ = body.Discard(1)
		default:
			return next[0], nil
		}
	}
}
