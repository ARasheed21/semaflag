// Package server answers HTTP requests.
package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/ARasheed21/semaflag/internal/rules"
)

// Handler returns the service's routes.
func Handler(memory *rules.Memory) http.Handler {
	mux := http.NewServeMux()
	// The host calls this all day, so it must never reach the database, or the
	// free database could never sleep.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		// Some text, because a browser shows nothing at all for an empty answer.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("GET /v1/sdk/rules", sdkRules(memory))
	return mux
}

// sdkRules gives an application the rules of the environment that its key
// belongs to. It answers from memory only, for the same reason as above.
func sdkRules(memory *rules.Memory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scheme, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		document, ok := memory.Find(key)
		if !ok || !strings.EqualFold(scheme, "Bearer") {
			// The same answer for a missing, unknown or revoked key, so it says
			// nothing about which keys exist.
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"a valid SDK key is required"}`+"\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// "private" keeps one key's rules out of shared caches, and "no-cache"
		// means: ask me before using a stored copy.
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("ETag", document.ETag)
		// ServeContent compares If-None-Match with the ETag and answers 304
		// without a body when the application already has these rules.
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(document.Body))
	}
}

// Serve answers requests until ctx is cancelled, then lets requests that are
// already running finish.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	// Go sets no time limits by default, so a slow client could hold a
	// connection open forever.
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	// ctx is already cancelled, so the last requests need a new time limit.
	finishing, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(finishing); err != nil {
		return err
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
