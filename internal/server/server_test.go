package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ARasheed21/semaflag/internal/rules"
)

func TestHealth(t *testing.T) {
	tests := []struct {
		method, path string
		want         int
	}{
		{"GET", "/healthz", http.StatusOK},
		{"POST", "/healthz", http.StatusMethodNotAllowed},
		{"GET", "/unknown", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			Handler(&rules.Memory{}).ServeHTTP(response, httptest.NewRequest(tt.method, tt.path, nil))
			if response.Code != tt.want {
				t.Errorf("got %d, want %d", response.Code, tt.want)
			}
		})
	}
}

// A deployment must not cut off a request that is already running.
func TestServeFinishesRunningRequests(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = io.WriteString(w, "done")
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, listener, handler) }()

	type answer struct {
		body string
		err  error
	}
	answered := make(chan answer, 1)
	go func() {
		response, err := http.Get("http://" + listener.Addr().String())
		if err != nil {
			answered <- answer{err: err}
			return
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		answered <- answer{string(body), err}
	}()

	<-started
	stop()
	select {
	case err := <-served:
		t.Fatalf("the server stopped while a request was running: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)

	if got := <-answered; got.err != nil || got.body != "done" {
		t.Errorf("got %q and error %v, want the full answer", got.body, got.err)
	}
	if err := <-served; err != nil {
		t.Errorf("stopping gave an error: %v", err)
	}
}
