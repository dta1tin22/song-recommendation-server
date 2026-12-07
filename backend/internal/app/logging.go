package app

import (
	"log"
	"net/http"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

// requestLogger logs one line per request without the query string.
//
// chi's DefaultLogFormatter prints r.RequestURI, which includes ?code=... and
// ?state=... on the Google callback. Those are single-use credentials: writing
// them to stdout would hand anyone with log access a replay window. Logging
// URL.Path only is the whole reason this file exists.
func requestLogger(next http.Handler) http.Handler {
	return chimiddleware.RequestLogger(pathOnlyLogFormatter{})(next)
}

type pathOnlyLogFormatter struct{}

func (pathOnlyLogFormatter) NewLogEntry(r *http.Request) chimiddleware.LogEntry {
	return &pathOnlyLogEntry{method: r.Method, path: r.URL.Path}
}

type pathOnlyLogEntry struct {
	method string
	path   string
}

func (e *pathOnlyLogEntry) Write(status, bytes int, _ http.Header, elapsed time.Duration, _ any) {
	log.Printf("%s %s %d %dB %s", e.method, e.path, status, bytes, elapsed)
}

func (e *pathOnlyLogEntry) Panic(v any, stack []byte) {
	log.Printf("%s %s panic: %v\n%s", e.method, e.path, v, stack)
}
