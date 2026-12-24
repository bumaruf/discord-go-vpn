package httpapi

import (
	"log"
	"net/http"
	"runtime/debug"

	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
)

// reportPanics reports a route's panic and answers 500. net/http already survives one, so it never
// reaches errorreport's crash file.
func reportPanics(reports *errorreport.Reporter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := &answerWatcher{ResponseWriter: w}
		defer func() {
			reason := recover()
			if reason == nil {
				return
			}
			if reason == http.ErrAbortHandler {
				panic(reason)
			}
			route := r.Pattern
			if route == "" {
				route = "unknown route"
			}
			log.Printf("panic in %s: %v\n%s", route, reason, debug.Stack())
			reports.Panic(route, reason)
			if answer.started {
				// Cut short, so what was already sent doesn't pass for a whole answer.
				panic(http.ErrAbortHandler)
			}
			http.Error(w, "o servidor falhou; tente de novo em instantes", http.StatusInternalServerError)
		}()
		next.ServeHTTP(answer, r)
	})
}

// answerWatcher tells whether an answer began.
type answerWatcher struct {
	http.ResponseWriter
	started bool
}

func (w *answerWatcher) WriteHeader(status int) {
	w.started = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *answerWatcher) Write(b []byte) (int, error) {
	w.started = true
	return w.ResponseWriter.Write(b)
}

// Flush is for the streams, which ask for an http.Flusher.
func (w *answerWatcher) Flush() {
	w.started = true
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *answerWatcher) Unwrap() http.ResponseWriter { return w.ResponseWriter }
