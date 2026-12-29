// Package testdb gives each test its own empty database.
package testdb

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// New creates a database on the server in TEST_DATABASE_URL, removes it after
// the test, and returns its address. Without that setting the test is skipped,
// except in CI, where a skipped test would hide a mistake.
func New(t *testing.T) string {
	t.Helper()
	server := os.Getenv("TEST_DATABASE_URL")
	if server == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL is not set")
		}
		t.Skip("TEST_DATABASE_URL is not set")
	}
	address, err := url.Parse(server)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL is not a valid address")
	}

	name := "semaflag_test_" + strings.ToLower(rand.Text())
	execute(t, server, "CREATE DATABASE "+name)
	t.Cleanup(func() { execute(t, server, "DROP DATABASE "+name+" WITH (FORCE)") })

	address.Path = "/" + name
	return address.String()
}

func execute(t *testing.T, server, statement string) {
	t.Helper()
	// Not t.Context, which is already cancelled when the cleanup runs.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	connection, err := pgx.Connect(ctx, server)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(ctx)
	if _, err := connection.Exec(ctx, statement); err != nil {
		t.Fatal(err)
	}
}
