package app

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBearerSchemeIgnoresCase(t *testing.T) {
	passed := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	for header, want := range map[string]int{
		"Bearer s3cret": http.StatusOK,
		"bearer s3cret": http.StatusOK,
		"bearer S3CRET": http.StatusUnauthorized,
		"Basic s3cret":  http.StatusUnauthorized,
		"s3cret":        http.StatusUnauthorized,
	} {
		request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		request.Header.Set("Authorization", header)
		response := httptest.NewRecorder()
		requireToken("s3cret", passed).ServeHTTP(response, request)
		if response.Code != want {
			t.Errorf("%q: status %d", header, response.Code)
		}
	}
}

// An answer may take as long as a call is allowed to, and no longer for ever.
func TestAnswersHaveADeadlineBeyondTheCallTimeout(t *testing.T) {
	server := newHTTPServer(":0", http.NotFoundHandler())
	if server.WriteTimeout <= server.ReadTimeout+callTimeout {
		t.Errorf("write timeout = %s", server.WriteTimeout)
	}
}

func TestRefusedRequestsAreLogged(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	request := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	request.RemoteAddr = "192.0.2.7:4711"
	request.Header.Set("Authorization", "Bearer wrong-token-value")
	requireToken("the-real-token-value", http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), request)

	got := log.String()
	if !strings.Contains(got, "192.0.2.7:4711") || strings.Contains(got, "token-value") {
		t.Errorf("log = %s", got)
	}
}
