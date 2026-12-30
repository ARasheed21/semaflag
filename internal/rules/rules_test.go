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
func TestReadWhileChanging(t *testing.T) {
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
		put(t, &m, checkout, flagAt(int64(i+1), true))
		m.RevokeKey(store.HashKey("b"))
	}
	close(done)
	readers.Wait()
}

// flagAt is the flag that environment makes, at one version.
func flagAt(version int64, enabled bool) store.SavedFlag {
	flag := environment("", enabled).Flags["new-checkout"]
	flag.Version = version
	return flag
}

var checkout = store.FlagRef{Project: "shop", Environment: "production", Flag: "new-checkout"}

func put(t *testing.T, m *Memory, ref store.FlagRef, flag store.SavedFlag) {
	t.Helper()
	if err := m.PutFlag(ref, flag); err != nil {
		t.Fatal(err)
	}
}

func isOn(t *testing.T, m *Memory, key, flag string) bool {
	t.Helper()
	var document struct {
		Flags map[string]struct{ Enabled bool }
	}
	if err := json.Unmarshal(find(t, m, key).Body, &document); err != nil {
		t.Fatal(err)
	}
	saved, ok := document.Flags[flag]
	if !ok {
		t.Fatalf("no flag %s in memory", flag)
	}
	return saved.Enabled
}

// duringReload runs change while a reload is paused with rules that it read
// before the change. The second time, the reload reads after.
func duringReload(t *testing.T, m *Memory, before, after store.Environment, change func()) {
	t.Helper()
	reading, resume := make(chan struct{}), make(chan struct{})
	reads := 0
	finished := make(chan error, 1)
	go func() {
		finished <- m.Reload(t.Context(), func(context.Context) ([]store.Environment, error) {
			if reads++; reads > 1 {
				return []store.Environment{after}, nil
			}
			close(reading)
			<-resume
			return []store.Environment{before}, nil
		})
	}()
	<-reading

	changed := make(chan struct{})
	go func() {
		defer close(changed) // also when change ends the test with Fatal
		change()
	}()
	select {
	case <-changed:
	case <-time.After(100 * time.Millisecond):
		t.Error("the change waited for the reload")
	}
	close(resume)
	<-changed
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if reads != 2 {
		t.Errorf("read the rules %d times, want 2", reads)
	}
}

// PRD requirement R4: a stop never waits for a reload and is never undone by it.
func TestStopDuringReload(t *testing.T) {
	on, off := environment("a", true), environment("a", false)
	on.Flags["new-checkout"], off.Flags["new-checkout"] = flagAt(1, true), flagAt(2, false)
	// Something that only the database knows, to see that the reload still counts.
	off.Flags["other"] = flagAt(1, true)

	var m Memory
	reload(t, &m, always(on))
	duringReload(t, &m, on, off, func() {
		put(t, &m, checkout, flagAt(2, false))
		if isOn(t, &m, "a", "new-checkout") {
			t.Error("the stop is not in memory while the reload is running")
		}
	})
	if isOn(t, &m, "a", "new-checkout") {
		t.Error("the reload undid the stop")
	}
	if !isOn(t, &m, "a", "other") {
		t.Error("the reload was lost")
	}
}

func TestRevokedKeyStaysRevoked(t *testing.T) {
	both, one := environment("a", true), environment("a", true)
	both.Keys = append(both.Keys, store.HashKey("b"))
	for name, inMemory := range map[string]store.Environment{
		"known key": both,
		// The old copy of the service made it during a deployment.
		"key that only the reload has seen": one,
	} {
		t.Run(name, func(t *testing.T) {
			var m Memory
			reload(t, &m, always(inMemory))
			gone := func(when string) {
				if _, ok := m.Find("b"); ok {
					t.Errorf("the revoked key works %s", when)
				}
				find(t, &m, "a")
			}
			duringReload(t, &m, both, one, func() {
				m.RevokeKey(store.HashKey("b"))
				gone("during the reload")
			})
			gone("after the reload")
			put(t, &m, checkout, flagAt(2, false))
			gone("after a flag changed")
		})
	}
}

func TestNewerVersionStays(t *testing.T) {
	var m Memory
	reload(t, &m, always(environment("a", true)))
	put(t, &m, checkout, flagAt(3, false))
	stopped := find(t, &m, "a")
	put(t, &m, checkout, flagAt(2, true))
	if find(t, &m, "a") != stopped {
		t.Error("an older version replaced a newer one")
	}
	put(t, &m, checkout, flagAt(4, true))
	if !isOn(t, &m, "a", "new-checkout") {
		t.Error("a newer version was ignored")
	}
}

func TestPutFlagChangesNothingElse(t *testing.T) {
	development := environment("dev", true)
	development.Name = "development"
	var m Memory
	reload(t, &m, always(environment("a", true), development))
	before := find(t, &m, "dev")

	other := checkout
	other.Flag = "other"
	put(t, &m, other, flagAt(1, false))
	if !isOn(t, &m, "a", "new-checkout") || isOn(t, &m, "a", "other") {
		t.Error("adding a flag changed another one")
	}
	if find(t, &m, "dev") != before {
		t.Error("a change in production reached development")
	}

	production := find(t, &m, "a")
	if err := m.PutFlag(checkout, store.SavedFlag{Version: 9, Settings: json.RawMessage(`[]`)}); err == nil {
		t.Error("unreadable settings gave no error")
	}
	if find(t, &m, "a") != production {
		t.Error("a refused change reached memory")
	}
}

// A changed flag must give the same document as a reload would. Otherwise every
// application downloads the rules again after a restart.
func TestPutFlagMatchesReload(t *testing.T) {
	var changed, reloaded Memory
	reload(t, &changed, always(environment("a", true)))
	put(t, &changed, checkout, flagAt(2, false))
	reload(t, &reloaded, always(environment("a", false)))
	if find(t, &changed, "a").ETag != find(t, &reloaded, "a").ETag {
		t.Error("the same rules have two ETags")
	}
}

// Many changes at the same moment: none may be lost.
func TestChangesAtTheSameTime(t *testing.T) {
	var m Memory
	reload(t, &m, always(environment("a", true)))
	var changes sync.WaitGroup
	for i := range 50 {
		changes.Go(func() {
			ref := checkout
			ref.Flag = fmt.Sprintf("flag-%d", i)
			if err := m.PutFlag(ref, flagAt(1, true)); err != nil {
				t.Error(err)
			}
		})
	}
	changes.Wait()
	for i := range 50 {
		isOn(t, &m, "a", fmt.Sprintf("flag-%d", i))
	}
}

// Each try gets its own 30 seconds, or one change could cancel a slow reload.
func TestSlowReloadStartsAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m Memory
		slow := func(ctx context.Context) ([]store.Environment, error) {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(20 * time.Second):
				return []store.Environment{environment("a", true)}, nil
			}
		}
		time.AfterFunc(10*time.Second, func() { m.RevokeKey(store.HashKey("b")) })
		start := time.Now()
		m.ReloadAfter(t.Context(), slow, 0)
		if took := time.Since(start); took != 40*time.Second {
			t.Errorf("took %s, want two tries of 20 seconds", took)
		}
		find(t, &m, "a")
	})
}

func TestReloadStopsWhenToldTo(t *testing.T) {
	var m Memory
	ctx, stop := context.WithCancel(t.Context())
	version := int64(0)
	err := m.Reload(ctx, func(context.Context) ([]store.Environment, error) {
		// Every read is disturbed by another change.
		if version++; version == 3 {
			stop()
		}
		put(t, &m, checkout, flagAt(version, false))
		return nil, nil
	})
	if !errors.Is(err, context.Canceled) || version != 3 {
		t.Errorf("got %v after %d reads", err, version)
	}
}
