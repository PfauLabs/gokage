// Package desk hands values from one handler to the next in the context of the request.
package desk

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

type key string

const (
	// userKey is put there and asked for.
	userKey key = "user"
	// streamKey is asked for only.
	streamKey key = "stream"
	// startedKey is put there only.
	startedKey key = "started"
)

// tenantKey is asked for, and nobody has a tenant.
type tenantKey struct{}

// placeKey is a variable, and both sides use it.
var placeKey = &struct{ name string }{"place"}

type langKey struct{}

// Note puts into the context what it knows.
func Note(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), userKey, r.Header.Get("User"))
		ctx = context.WithValue(ctx, startedKey, time.Now())
		ctx = context.WithValue(ctx, placeKey, r.URL.Path)
		ctx = context.WithValue(ctx, langKey{}, r.Header.Get("Accept-Language"))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Answer asks for it.
func Answer(w http.ResponseWriter, r *http.Request) {
	user, _ := r.Context().Value(userKey).(string)
	if stream, _ := r.Context().Value(streamKey).(bool); stream {
		w.Header().Set("Transfer-Encoding", "chunked")
	}
	fmt.Fprintln(w, user, r.Context().Value(tenantKey{}), r.Context().Value(placeKey), r.Context().Value(langKey{}))
}
