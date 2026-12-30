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
	"maps"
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
// is being changed. The zero value is empty and ready to use.
type Memory struct {
	// A snapshot is never edited, only replaced as a whole. Readers therefore
	// need no lock and cannot see half of a change.
	current atomic.Pointer[snapshot]
}

type snapshot struct {
	environments map[place]*ruleSet
	keys         map[store.KeyHash]place
}

// place names one environment of one project.
type place struct{ project, environment string }

// ruleSet is one environment: its flags, and the same flags ready to send.
type ruleSet struct {
	flags    map[string]store.SavedFlag
	document *Document
}

// Find returns the rules that an SDK key opens.
func (m *Memory) Find(key string) (*Document, bool) {
	now := m.current.Load()
	if now == nil {
		return nil, false
	}
	where, ok := now.keys[store.HashKey(key)]
	if !ok {
		return nil, false
	}
	return now.environments[where].document, true
}

// Environments counts the environments in memory.
func (m *Memory) Environments() int {
	if now := m.current.Load(); now != nil {
		return len(now.environments)
	}
	return 0
}

// replace is the only way to change memory. It asks next for a new snapshot and
// puts it in place only if nobody else replaced the old one meanwhile. Otherwise
// that work is based on old rules, so it is thrown away and done again.
//
// Nobody waits for a lock here. A slow reload can never hold up a stop, because
// the stop goes first and the reload is the one that starts again.
func (m *Memory) replace(next func(old *snapshot) (*snapshot, error)) error {
	for {
		old := m.current.Load()
		given := old
		if given == nil {
			given = &snapshot{}
		}
		made, err := next(given)
		if err != nil {
			return err
		}
		if made == given || m.current.CompareAndSwap(old, made) {
			return nil
		}
	}
}

// Reload replaces everything with what load returns. If anything goes wrong,
// the rules that were there stay in use. If a change arrives while load is
// running, load runs again, until ctx ends.
func (m *Memory) Reload(ctx context.Context, load Load) error {
	return m.replace(func(*snapshot) (*snapshot, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		environments, err := load(ctx)
		if err != nil {
			return nil, err
		}
		made := &snapshot{environments: map[place]*ruleSet{}, keys: map[store.KeyHash]place{}}
		for _, environment := range environments {
			where := place{environment.Project, environment.Name}
			if made.environments[where], err = newRuleSet(where, environment.Flags); err != nil {
				return nil, err
			}
			for _, key := range environment.Keys {
				made.keys[key] = where
			}
		}
		return made, nil
	})
}

// PutFlag puts one flag in memory, exactly as it was just saved. It does nothing
// if memory already has this version or a newer one, because two changes can
// arrive here in another order than they were saved.
//
// Take the settings from the database, not from the request. PostgreSQL reorders
// JSON names, so the same settings would otherwise have two ETags.
func (m *Memory) PutFlag(ref store.FlagRef, flag store.SavedFlag) error {
	where := place{ref.Project, ref.Environment}
	return m.replace(func(old *snapshot) (*snapshot, error) {
		flags := map[string]store.SavedFlag{}
		if rules, ok := old.environments[where]; ok {
			if known, ok := rules.flags[ref.Flag]; ok && known.Version >= flag.Version {
				return old, nil
			}
			maps.Copy(flags, rules.flags)
		}
		flags[ref.Flag] = flag
		changed, err := newRuleSet(where, flags)
		if err != nil {
			return nil, err
		}
		environments := map[place]*ruleSet{}
		maps.Copy(environments, old.environments)
		environments[where] = changed
		return &snapshot{environments: environments, keys: old.keys}, nil
	})
}

// RevokeKey makes a key stop working. Call it after the key is revoked in the
// database, or the next reload brings the key back.
func (m *Memory) RevokeKey(hash store.KeyHash) {
	_ = m.replace(func(old *snapshot) (*snapshot, error) { // never fails: next has no errors
		keys := map[store.KeyHash]place{}
		maps.Copy(keys, old.keys)
		delete(keys, hash)
		// A new snapshot even if the key was not here: a reload that is running
		// may have read it before it was revoked, and must start again.
		return &snapshot{environments: old.environments, keys: keys}, nil
	})
}

// ReloadAfter reloads once after each delay, counted from now, until ctx is
// cancelled. The delays must be in increasing order.
func (m *Memory) ReloadAfter(ctx context.Context, load Load, delays ...time.Duration) {
	limited := func(ctx context.Context) ([]store.Environment, error) {
		// For each try, not for all together: a reload that starts again because
		// of a change must not run out of time because of it.
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return load(ctx)
	}
	start := time.Now()
	for _, delay := range delays {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(start.Add(delay))):
		}
		if err := m.Reload(ctx, limited); err != nil && ctx.Err() == nil {
			slog.Error("could not reread the rules, keeping the ones in memory", "error", err)
		}
	}
}

func newRuleSet(where place, flags map[string]store.SavedFlag) (*ruleSet, error) {
	document, err := newDocument(where, flags)
	if err != nil {
		return nil, fmt.Errorf("prepare %s/%s: %w", where.project, where.environment, err)
	}
	return &ruleSet{flags: flags, document: document}, nil
}

// newDocument builds the JSON for one environment. Go sorts the names in a map,
// so the same rules give the same bytes and the same ETag, even after a restart.
func newDocument(where place, saved map[string]store.SavedFlag) (*Document, error) {
	flags := make(map[string]map[string]any, len(saved))
	for name, one := range saved {
		flag := map[string]any{}
		// The settings are copied as they are and not checked again: an SDK
		// that cannot read one flag uses its default for that flag only.
		var settings map[string]json.RawMessage
		if err := json.Unmarshal(one.Settings, &settings); err != nil {
			return nil, fmt.Errorf("flag %s: %w", name, err)
		}
		for part, value := range settings {
			flag[part] = value
		}
		flag["type"], flag["salt"], flag["enabled"] = one.Type, one.Salt, one.Enabled
		flags[name] = flag
	}
	body, err := json.Marshal(map[string]any{
		"project":     where.project,
		"environment": where.environment,
		"flags":       flags,
	})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	return &Document{ETag: `"` + hex.EncodeToString(sum[:]) + `"`, Body: body}, nil
}
