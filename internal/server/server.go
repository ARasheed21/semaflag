// Package server answers HTTP requests.
package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"time"
)

// Handler returns the service's routes.
func Handler() http.Handler {
	mux := http.NewServeMux()
	// The host calls this all day, so it must never reach the database, or the
	// free database could never sleep.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		// Some text, because a browser shows nothing at all for an empty answer.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok\n")
	})
	return mux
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
