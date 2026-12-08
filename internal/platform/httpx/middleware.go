// Package httpx is the HTTP plumbing every service shares: middleware, JSON helpers,
// and one consistent way to turn errors into responses.
package httpx

import (
	"net/http"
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


