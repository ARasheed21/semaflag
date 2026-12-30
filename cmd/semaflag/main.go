// Command semaflag is the feature flag service.
//
//	semaflag migrate               update the database tables, then exit
//	semaflag serve                 answer requests until told to stop
//	semaflag token create <name>   make an admin token and show it once
//	semaflag token revoke <name>   stop an admin token from working
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/ARasheed21/semaflag/internal/rules"
	"github.com/ARasheed21/semaflag/internal/server"
	"github.com/ARasheed21/semaflag/internal/store"
)

// startLimit covers a free database that has to wake up first.
const startLimit = 30 * time.Second

// During a deployment the old copy of the service can still save a change after
// the new copy has read the rules. Rereading twice picks that up. Rereading
// forever would keep the free database awake.
var rereadAfter = []time.Duration{time.Minute, 5 * time.Minute}

var errUsage = errors.New("usage: semaflag migrate | serve | token create <name> | token revoke <name>")

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	// The context is cancelled when the host asks the program to stop.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

// run takes the settings and the output as arguments so that tests can supply
// their own.
func run(ctx context.Context, args []string, getenv func(string) string, out io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	wanted := 1
	if args[0] == "token" {
		wanted = 3
	}
	if len(args) != wanted {
		return errUsage
	}
	databaseURL := getenv("DATABASE_URL")
	// Every other command needs the login that owns the tables. The running
	// service should use one that cannot change the history or admin tokens.
	if owner := getenv("MIGRATE_DATABASE_URL"); owner != "" && args[0] != "serve" {
		databaseURL = owner
	}
	if databaseURL == "" {
		return errors.New("DATABASE_URL is not set")
	}

	switch args[0] {
	case "migrate":
		return migrate(ctx, databaseURL)
	case "token":
		return changeToken(ctx, databaseURL, args[1], args[2], out)
	case "serve":
		port := getenv("PORT")
		if port == "" {
			port = "8080"
		}
		return serve(ctx, databaseURL, port)
	default:
		// Not repeated, because it may be a pasted token and errors are logged.
		return errUsage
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

// changeToken never puts the name in an error, because errors are logged and
// someone may paste the token itself where the name belongs.
func changeToken(ctx context.Context, databaseURL, action, name string, out io.Writer) error {
	if action != "create" && action != "revoke" {
		return errUsage
	}
	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()
	db, err := store.Open(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("open the database: %w", err)
	}
	defer db.Close()

	if action == "revoke" {
		if err := db.RevokeAdminToken(ctx, name); err != nil {
			return fmt.Errorf("revoke the admin token: %w", err)
		}
		_, err := fmt.Fprintln(out, "Revoked. Its name stays in the history and cannot be used again.")
		return err
	}
	token, err := db.CreateAdminToken(ctx, name)
	if err != nil {
		return fmt.Errorf("create the admin token: %w", err)
	}
	// Printed and not logged: logs are kept, and this is shown only once.
	_, err = fmt.Fprintf(out, "%s\n\nSave it now in a password manager. It cannot be shown again.\n", token)
	return err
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
	memory := &rules.Memory{}
	if err := memory.Reload(starting, db.Load); err != nil {
		return err
	}

	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return err
	}
	slog.Info("ready", "port", port, "environments", memory.Environments())

	// Deferred calls run last to first: stop rereading, wait for it to end, and
	// only then close the database above.
	var rereading sync.WaitGroup
	defer rereading.Wait()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	rereading.Go(func() { memory.ReloadAfter(ctx, db.Load, rereadAfter...) })

	return server.Serve(ctx, listener, server.Handler(memory))
}
