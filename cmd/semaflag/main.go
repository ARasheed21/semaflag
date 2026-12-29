// Command semaflag is the feature flag service.
//
//	semaflag migrate   update the database tables, then exit
//	semaflag serve     answer requests until told to stop
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ARasheed21/semaflag/internal/server"
	"github.com/ARasheed21/semaflag/internal/store"
)

// startLimit covers a free database that has to wake up first.
const startLimit = 30 * time.Second

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	// The context is cancelled when the host asks the program to stop.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Getenv); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

// run takes the settings as a function so that tests can supply their own.
func run(ctx context.Context, args []string, getenv func(string) string) error {
	if len(args) != 1 {
		return errors.New("usage: semaflag migrate | serve")
	}
	databaseURL := getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is not set")
	}

	switch args[0] {
	case "migrate":
		// The login that owns the tables. The running service should use one
		// that cannot change the history.
		if owner := getenv("MIGRATE_DATABASE_URL"); owner != "" {
			databaseURL = owner
		}
		return migrate(ctx, databaseURL)
	case "serve":
		port := getenv("PORT")
		if port == "" {
			port = "8080"
		}
		return serve(ctx, databaseURL, port)
	default:
		return fmt.Errorf("unknown command %q, use migrate or serve", args[0])
	}
}

func migrate(ctx context.Context, databaseURL string) error {
	version, err := store.Migrate(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("update the database: %w", err)
	}
	slog.Info("database is up to date", "version", version)
	return nil
}

func serve(ctx context.Context, databaseURL, port string) error {
	starting, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()

	db, err := store.Open(starting, databaseURL)
	if err != nil {
		return fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()

	// Requests are accepted only after this works, so the host keeps the old
	// version running when a new one cannot read its data.
	environments, err := db.Environments(starting)
	if err != nil {
		return fmt.Errorf("load environments: %w", err)
	}

	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return err
	}
	slog.Info("ready", "port", port, "environments", len(environments))
	return server.Serve(ctx, listener, server.Handler())
}
