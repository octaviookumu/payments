package httpx

import (
	"net/http"
	"strconv"

	"github.com/octaviookumu/payments/internal/platform/apperr"
)

// HandlerFunc is a HTTP handler that returns its error instead of writing it.
// The error goes to the client through Error, like every other error. Only
// return one before writing anything to w.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func (f HandlerFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := f(w, r); err != nil {
		Error(w, r, err)
	}
}

// QueryInt returns the query parameter key as an int, or def if it's absent.
// A value that isn't a whole number is a validation error on that parameter.
func QueryInt(r *http.Request, key string, defaultVal int) (int, error) {
	s := r.URL.Query().Get(key)
	if s == "" {
		return defaultVal, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		var v apperr.ValidationError
		v.Add(key, "must be a whole number")
		return 0, v.Err()
	}
	return n, nil
}


