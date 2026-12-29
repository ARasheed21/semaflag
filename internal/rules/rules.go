// Package rules keeps every environment's rules in memory, ready to send, so
// that applications asking for changes never wake the database.
package rules

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ARasheed21/semaflag/internal/store"
)

// Document is what one application downloads.
type Document struct {
	// ETag changes exactly when Body does.
	ETag string
	Body []byte
}

// Load reads all rules from where they are saved.
type Load func(context.Context) ([]store.Environment, error)

// Memory holds the current rules. Any number of requests can read it while it
// is being replaced. The zero value is empty and ready to use.
type Memory struct {
	// Readers take the whole snapshot at once and it is never edited, so they
	// need no lock and cannot see half of a change.
	current atomic.Pointer[snapshot]
	// Reloads take turns, or a slow one could put older rules back.
	reloading sync.Mutex
}

type snapshot struct {
	environments int
	byKey        map[store.KeyHash]*Document
}

// Find returns the rules that an SDK key opens.
func (m *Memory) Find(key string) (*Document, bool) {
	now := m.current.Load()
	if now == nil {
		return nil, false
	}
	document, ok := now.byKey[store.HashKey(key)]
	return document, ok
}

// Environments counts the environments in memory.
func (m *Memory) Environments() int {
	if now := m.current.Load(); now != nil {
		return now.environments
	}
	return 0
}

// Reload replaces everything with what load returns. If anything goes wrong,
// the rules that were there stay in use.
func (m *Memory) Reload(ctx context.Context, load Load) error {
	m.reloading.Lock()
	defer m.reloading.Unlock()

	environments, err := load(ctx)
	if err != nil {
		return err
	}
	next := &snapshot{environments: len(environments), byKey: map[store.KeyHash]*Document{}}
	for _, environment := range environments {
		document, err := newDocument(environment)
		if err != nil {
			return fmt.Errorf("prepare %s/%s: %w", environment.Project, environment.Name, err)
		}
		for _, key := range environment.Keys {
			next.byKey[key] = document
		}
	}
	m.current.Store(next)
	return nil
}

// ReloadAfter reloads once after each delay, counted from now, until ctx is
// cancelled. The delays must be in increasing order.
func (m *Memory) ReloadAfter(ctx context.Context, load Load, delays ...time.Duration) {
	start := time.Now()
	for _, delay := range delays {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(start.Add(delay))):
		}
		if err := m.reloadWithLimit(ctx, load); err != nil && ctx.Err() == nil {
			slog.Error("could not reread the rules, keeping the ones in memory", "error", err)
		}
	}
}

func (m *Memory) reloadWithLimit(ctx context.Context, load Load) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return m.Reload(ctx, load)
}

// newDocument builds the JSON for one environment. Go sorts the names in a map,
// so the same rules give the same bytes and the same ETag, even after a restart.
func newDocument(environment store.Environment) (*Document, error) {
	flags := make(map[string]map[string]any, len(environment.Flags))
	for name, saved := range environment.Flags {
		flag := map[string]any{}
		// The settings are copied as they are and not checked again: an SDK
		// that cannot read one flag uses its default for that flag only.
		var settings map[string]json.RawMessage
		if err := json.Unmarshal(saved.Settings, &settings); err != nil {
			return nil, fmt.Errorf("flag %s: %w", name, err)
		}
		for part, value := range settings {
			flag[part] = value
		}
		flag["type"], flag["salt"], flag["enabled"] = saved.Type, saved.Salt, saved.Enabled
		flags[name] = flag
	}
	body, err := json.Marshal(map[string]any{
		"project":     environment.Project,
		"environment": environment.Name,
		"flags":       flags,
	})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	return &Document{ETag: `"` + hex.EncodeToString(sum[:]) + `"`, Body: body}, nil
}
