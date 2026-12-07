package app

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// The whole point of requestLogger: a query string can carry the OAuth code and
// state, and neither may reach the log.
func TestRequestLoggerOmitsQueryString(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(log.Writer())

	r := chi.NewRouter()
	r.Use(requestLogger)
	r.Get("/api/v1/auth/google/callback", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusFound)
	})

	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/auth/google/callback?code=SECRET-CODE&state=SECRET-STATE", nil)
	r.ServeHTTP(httptest.NewRecorder(), req)

	out := buf.String()
	if !strings.Contains(out, "/api/v1/auth/google/callback") {
		t.Errorf("log line %q does not name the path", out)
	}
	if strings.Contains(out, "SECRET-CODE") || strings.Contains(out, "SECRET-STATE") {
		t.Errorf("log line leaked the query string: %q", out)
	}
	if strings.Contains(out, "code=") || strings.Contains(out, "?") {
		t.Errorf("log line contains a query separator: %q", out)
	}
	if !strings.Contains(out, "302") {
		t.Errorf("log line %q does not contain the status", out)
	}
}

func TestRequestLoggerRecordsMethod(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(log.Writer())

	r := chi.NewRouter()
	r.Use(requestLogger)
	r.Post("/api/v1/auth/google/exchange", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})

	r.ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequest(http.MethodPost, "/api/v1/auth/google/exchange", nil))

	out := buf.String()
	if !strings.Contains(out, "POST") {
		t.Errorf("log line %q does not contain the method", out)
	}
	if !strings.Contains(out, "401") {
		t.Errorf("log line %q does not contain the status", out)
	}
}
