// Package httpx is the HTTP plumbing every service shares: middleware, JSON helpers,
// and one consistent way to turn errors into responses.
package httpx

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"slices"
)

// Middleware wraps a handler to add behaviour around every request.
type Middleware func(http.Handler) http.Handler

// Chain wraps h in mw. The first middleware is the outermost: it sees the request first, and the response last.
func Chain(h http.Handler, mw ...Middleware) http.Handler {
	for _, m := range slices.Backward(mw) {
		h = m(h)
	}
	return h
}

// Recover turns a panic in a handler into a 500 JSON error, and logs it with its stack trace
func Recover(logger *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				if v == http.ErrAbortHandler {
					panic(v) // a deliberate abort: let net/http handle it
				}
				logger.ErrorContext(r.Context(), "panic recovered", "panic", v, "stack", string(debug.Stack()))
				writeError(w, r, http.StatusInternalServerError, errorDetail{
					Code:    "internal",
					Message: "internal server error",
				})
			}()
			next.ServeHTTP(w, r)
		})
	}
}
