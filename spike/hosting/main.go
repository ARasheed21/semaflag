// Command hosting is a throwaway test, not product code. It answers the same
// request the real service will answer most often, "has anything changed?", so
// we can measure what that costs on free hosting before building features.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	// The context is cancelled when the host asks the program to stop.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rules, err := sampleRules(500)
	if err != nil {
		return err
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           newHandler(rules),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.Info("listening", "port", port, "ruleset_bytes", len(rules))

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	// Finish requests that are already running, for at most 10 seconds.
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		return err
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newHandler serves one fixed ruleset from memory.
func newHandler(rules []byte) http.Handler {
	sum := sha256.Sum256(rules)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v1/ruleset", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(rules); err != nil {
			slog.Warn("could not send the ruleset", "error", err)
		}
	})
	return mux
}

// sampleRules builds a ruleset with as many flags as the product allows.
func sampleRules(flags int) ([]byte, error) {
	type flag struct {
		Type    string         `json:"type"`
		Enabled bool           `json:"enabled"`
		Values  map[string]any `json:"values"`
	}
	all := make(map[string]flag, flags)
	for i := range flags {
		all[fmt.Sprintf("flag-%03d", i)] = flag{
			Type:    "boolean",
			Enabled: i%2 == 0,
			Values:  map[string]any{"on": true, "off": false},
		}
	}
	// JSON sorts map keys, so the same rules always give the same ETag.
	return json.Marshal(all)
}
