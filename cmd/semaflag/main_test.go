package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ARasheed21/semaflag/internal/testdb"
)

func settings(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestMigrateServeAndStop(t *testing.T) {
	owner := testdb.New(t)
	env := map[string]string{
		"MIGRATE_DATABASE_URL": owner,
		"DATABASE_URL":         owner + "&role=semaflag_service",
		"PORT":                 freePort(t),
	}

	if err := run(t.Context(), []string{"serve"}, settings(env), io.Discard); err == nil {
		t.Fatal("served without its tables")
	}
	if err := run(t.Context(), []string{"migrate"}, settings(env), io.Discard); err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	served := make(chan error, 1)
	go func() { served <- run(ctx, []string{"serve"}, settings(env), io.Discard) }()
	waitUntilHealthy(t, "http://127.0.0.1:"+env["PORT"]+"/healthz")

	stop()
	if err := <-served; err != nil {
		t.Errorf("stopping gave an error: %v", err)
	}
}

func TestTokenCommand(t *testing.T) {
	env := settings(map[string]string{"MIGRATE_DATABASE_URL": testdb.New(t)})
	if err := run(t.Context(), []string{"migrate"}, env, io.Discard); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := run(t.Context(), []string{"token", "create", "ahmed"}, env, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "semaflag_admin_") != 1 {
		t.Error("creating must show the token exactly once")
	}
	if err := run(t.Context(), []string{"token", "revoke", "ahmed"}, env, io.Discard); err != nil {
		t.Fatal(err)
	}
	// Someone may paste the token where the name belongs, and errors are logged.
	token, _, _ := strings.Cut(out.String(), "\n")
	for _, action := range []string{"create", "revoke"} {
		err := run(t.Context(), []string{"token", action, token}, env, io.Discard)
		if err == nil || strings.Contains(err.Error(), token) {
			t.Errorf("%s must fail without repeating what was typed", action)
		}
	}
}

func TestRunRefusesBadSettings(t *testing.T) {
	const password = "do-not-print-me"
	tests := []struct {
		name, databaseURL string
		args              []string
	}{
		{"no command", "postgres://localhost/x", nil},
		{"unknown command", "postgres://localhost/x", []string{"delete"}},
		{"a secret pasted as the command", "postgres://localhost/x", []string{password}},
		{"token without a name", "postgres://localhost/x", []string{"token", "create"}},
		{"unknown token command", "postgres://localhost/x", []string{"token", "show", "ahmed"}},
		{"no database", "", []string{"serve"}},
		{"invalid address", "postgres://me:" + password + "@localhost:port/x", []string{"serve"}},
		{"nothing listening", "postgres://me:" + password + "@127.0.0.1:1/x", []string{"serve"}},
		{"nothing listening for migrate", "postgres://me:" + password + "@127.0.0.1:1/x", []string{"migrate"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := run(t.Context(), tt.args, settings(map[string]string{"DATABASE_URL": tt.databaseURL}), io.Discard)
			if err == nil {
				t.Fatal("no error")
			}
			// The error is logged, so it must not contain a secret.
			if strings.Contains(err.Error(), password) {
				t.Error("the error contains a secret")
			}
		})
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func waitUntilHealthy(t *testing.T, address string) {
	t.Helper()
	for range 100 {
		response, err := http.Get(address)
		if err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the service did not become healthy within 5 seconds")
}
