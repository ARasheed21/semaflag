package rules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ARasheed21/semaflag/internal/evaluate"
	"github.com/ARasheed21/semaflag/internal/store"
)

func environment(key string, enabled bool) store.Environment {
	return store.Environment{
		Project: "shop", Name: "production",
		Keys: []store.KeyHash{store.HashKey(key)},
		Flags: map[string]store.SavedFlag{"new-checkout": {
			Type: evaluate.Boolean, Salt: "s1", Enabled: enabled,
			Settings: json.RawMessage(`{"off_variant": "off", "variants": {"on": 12345678901234567890, "off": false}, "rules": [], "default": {"variant": "on"}}`),
		}},
	}
}

func always(environments ...store.Environment) Load {
	return func(context.Context) ([]store.Environment, error) { return environments, nil }
}

func find(t *testing.T, m *Memory, key string) *Document {
	t.Helper()
	document, ok := m.Find(key)
	if !ok {
		t.Fatalf("the key %q opens nothing", key)
	}
	return document
}

func reload(t *testing.T, m *Memory, load Load) {
	t.Helper()
	if err := m.Reload(t.Context(), load); err != nil {
		t.Fatal(err)
	}
}

func TestDocument(t *testing.T) {
	var m Memory
	reload(t, &m, always(environment("a", true)))
	want := `{"environment":"production","flags":{"new-checkout":{"default":{"variant":"on"},"enabled":true,` +
		`"off_variant":"off","rules":[],"salt":"s1","type":"boolean","variants":{"on":12345678901234567890,"off":false}}},"project":"shop"}`
	if got := string(find(t, &m, "a").Body); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// The ETag decides whether applications download again, so it must change with
// the rules and only with the rules.
func TestETag(t *testing.T) {
	var m Memory
	etag := func(e store.Environment) string {
		reload(t, &m, always(e))
		return find(t, &m, "a").ETag
	}
	on := etag(environment("a", true))
	if again := etag(environment("a", true)); again != on {
		t.Error("the same rules gave another ETag")
	}
	if off := etag(environment("a", false)); off == on {
		t.Error("different rules gave the same ETag")
	}
}

func TestReloadReplacesKeys(t *testing.T) {
	var m Memory
	if _, ok := m.Find("old"); ok {
		t.Error("an empty memory accepted a key")
	}
	reload(t, &m, always(environment("old", true)))
	reload(t, &m, always(environment("new", true)))
	find(t, &m, "new")
	if _, ok := m.Find("old"); ok {
		t.Error("a revoked key still works")
	}
}

func TestFailedReloadKeepsTheRules(t *testing.T) {
	broken := environment("a", false)
	broken.Flags["new-checkout"] = store.SavedFlag{Settings: json.RawMessage(`[]`)}
	failures := map[string]Load{
		"the database is down": func(context.Context) ([]store.Environment, error) { return nil, errors.New("down") },
		"unreadable settings":  always(broken),
	}
	for name, load := range failures {
		t.Run(name, func(t *testing.T) {
			var m Memory
			reload(t, &m, always(environment("a", true)))
			before := find(t, &m, "a")
			if err := m.Reload(t.Context(), load); err == nil {
				t.Error("no error")
			}
			if find(t, &m, "a") != before {
				t.Error("the rules changed")
			}
		})
	}
}

// synctest runs this with a pretend clock, so six minutes take no time.
func TestReloadAfter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m Memory
		var at []time.Duration
		start := time.Now()
		load := func(context.Context) ([]store.Environment, error) {
			at = append(at, time.Since(start))
			return nil, errors.New("a failure must not stop the next try")
		}
		m.ReloadAfter(t.Context(), load, time.Minute, 5*time.Minute)
		if got := fmt.Sprint(at); got != "[1m0s 5m0s]" {
			t.Errorf("reloaded after %s", got)
		}

		ctx, stop := context.WithCancel(t.Context())
		stop()
		at = nil
		m.ReloadAfter(ctx, load, time.Minute)
		if len(at) != 0 {
			t.Error("reloaded after being told to stop")
		}
	})
}

// The race detector fails this if a reader can see a snapshot being edited.
func TestReadWhileReloading(t *testing.T) {
	var m Memory
	reload(t, &m, always(environment("a", true)))
	var readers sync.WaitGroup
	done := make(chan struct{})
	for range 4 {
		readers.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				if _, ok := m.Find("a"); !ok {
					t.Error("the rules disappeared for a moment")
					return
				}
			}
		})
	}
	for i := range 200 {
		reload(t, &m, always(environment("a", i%2 == 0)))
	}
	close(done)
	readers.Wait()
}
