package store

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/ARasheed21/semaflag/internal/evaluate"
	"github.com/ARasheed21/semaflag/internal/testdb"
)

var (
	production  = FlagRef{"shop", "production", "new-checkout"}
	development = FlagRef{"shop", "development", "new-checkout"}
)

func onOff() evaluate.Settings {
	return evaluate.Settings{
		OffVariant: "off",
		Variants:   map[string]json.RawMessage{"on": json.RawMessage("true"), "off": json.RawMessage("false")},
		Default:    evaluate.Serve{Variant: "on"},
	}
}

// openWithFlag gives a store that works with the same limited rights as the
// live service, and one flag to change.
func openWithFlag(t *testing.T) *Store {
	t.Helper()
	address := testdb.New(t)
	if _, err := Migrate(t.Context(), address); err != nil {
		t.Fatal(err)
	}
	db, err := Open(t.Context(), address+"&role=semaflag_service")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := db.CreateProject(t.Context(), "ahmed", "shop"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateFlag(t.Context(), "ahmed", "shop", "new-checkout", evaluate.Boolean, onOff()); err != nil {
		t.Fatal(err)
	}
	return db
}

func history(t *testing.T, db *Store) []Change {
	t.Helper()
	changes, err := db.History(t.Context(), "shop", "new-checkout", 100)
	if err != nil {
		t.Fatal(err)
	}
	return changes
}

func state(t *testing.T, saved json.RawMessage) State {
	t.Helper()
	var s State
	if err := json.Unmarshal(saved, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// PRD requirements R1 and R7.
func TestChangeOneEnvironment(t *testing.T) {
	db := openWithFlag(t)
	version, err := db.UpdateFlag(t.Context(), "sara", development, 1, true, onOff())
	if err != nil || version != 2 {
		t.Fatalf("got version %d and error %v, want version 2", version, err)
	}

	changes := history(t, db)
	if len(changes) != 2 {
		t.Fatalf("got %d records, want 2", len(changes))
	}
	last := changes[0]
	if last.Actor != "sara" || last.Action != "flag.update" || last.Environment != "development" || last.At.IsZero() {
		t.Errorf("got %+v", last)
	}
	if before, after := state(t, last.Before), state(t, last.After); before.Enabled || !after.Enabled || after.Version != 2 {
		t.Errorf("got before %+v and after %+v", before, after)
	}

	// Memory needs the version to tell a newer change from an older one.
	environments, err := db.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, environment := range environments {
		want := map[string]int64{"development": 2, "production": 1}[environment.Name]
		if got := environment.Flags["new-checkout"].Version; got != want {
			t.Errorf("loaded version %d in %s, want %d", got, environment.Name, want)
		}
	}

	// Production still has its first version and is off, so stopping it is no change.
	version, err = db.StopFlag(t.Context(), "sara", production)
	if err != nil || version != 1 {
		t.Errorf("production is at version %d with error %v, want 1", version, err)
	}
	if got := len(history(t, db)); got != 2 {
		t.Errorf("stopping a stopped flag added a record: %d", got)
	}
}

// PRD requirement R8.
func TestOnlyOneOfTwoSavesWins(t *testing.T) {
	db := openWithFlag(t)
	const people = 5
	results := make([]error, people)
	var wait sync.WaitGroup
	for i := range people {
		wait.Go(func() {
			_, results[i] = db.UpdateFlag(t.Context(), "someone", production, 1, true, onOff())
		})
	}
	wait.Wait()

	saved := 0
	for _, err := range results {
		if err == nil {
			saved++
		} else if !errors.Is(err, ErrConflict) {
			t.Errorf("got %v, want a conflict", err)
		}
	}
	if saved != 1 {
		t.Errorf("%d saves succeeded, want 1", saved)
	}
	if got := len(history(t, db)); got != 2 {
		t.Errorf("got %d records, want 2: refused saves must leave none", got)
	}
}

// PRD requirement R4: stopping works even if someone else just saved.
func TestStopNeverConflicts(t *testing.T) {
	db := openWithFlag(t)
	for version := range int64(3) {
		if _, err := db.UpdateFlag(t.Context(), "sara", production, version+1, true, onOff()); err != nil {
			t.Fatal(err)
		}
	}
	version, err := db.StopFlag(t.Context(), "ahmed", production)
	if err != nil || version != 5 {
		t.Fatalf("got version %d and error %v, want version 5", version, err)
	}
	last := history(t, db)[0]
	if last.Action != "flag.stop" || state(t, last.After).Enabled {
		t.Errorf("got %+v", last)
	}
}

func TestHistoryCannotBeChanged(t *testing.T) {
	db := openWithFlag(t)
	for _, statement := range []string{
		"UPDATE audit_logs SET actor = 'nobody'",
		"DELETE FROM audit_logs",
		"TRUNCATE audit_logs",
		"DROP TABLE audit_logs",
	} {
		if _, err := db.pool.Exec(t.Context(), statement); err == nil {
			t.Errorf("allowed: %s", statement)
		}
	}
}

func TestNoRecordNoChange(t *testing.T) {
	db := openWithFlag(t)
	// The history refuses an empty name, so the change must be undone too.
	if _, err := db.UpdateFlag(t.Context(), "", production, 1, true, onOff()); err == nil {
		t.Fatal("saved a change without knowing who made it")
	}
	if version, err := db.StopFlag(t.Context(), "ahmed", production); err != nil || version != 1 {
		t.Errorf("got version %d and error %v, want the first version, still off", version, err)
	}
}

func TestRefusals(t *testing.T) {
	db := openWithFlag(t)
	missing := FlagRef{"shop", "production", "unknown"}
	if _, err := db.StopFlag(t.Context(), "ahmed", missing); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown flag: got %v", err)
	}
	if err := db.CreateFlag(t.Context(), "ahmed", "unknown", "x", evaluate.Boolean, onOff()); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown project: got %v", err)
	}
	if err := db.CreateFlag(t.Context(), "ahmed", "shop", "new-checkout", evaluate.Boolean, onOff()); !errors.Is(err, ErrExists) {
		t.Errorf("same flag twice: got %v", err)
	}
	var refused *InvalidError
	if err := db.CreateFlag(t.Context(), "ahmed", "shop", "New Checkout", evaluate.Boolean, onOff()); !errors.As(err, &refused) {
		t.Errorf("bad name: got %v", err)
	}
}

func TestValidate(t *testing.T) {
	rule := func(id string, values ...any) evaluate.Rule {
		return evaluate.Rule{ID: id, Serve: evaluate.Serve{Variant: "on"}, Conditions: []evaluate.Condition{
			{Attribute: "provider", Operator: evaluate.In, Values: values},
		}}
	}
	tests := []struct {
		name string
		edit func(*evaluate.Settings)
		want string // part of the reason, or empty if it is allowed
	}{
		{"allowed", func(s *evaluate.Settings) { s.Rules = []evaluate.Rule{rule("a", "p1", "p2")} }, ""},
		{"email address", func(s *evaluate.Settings) { s.Rules = []evaluate.Rule{rule("a", "someone@example.com")} }, "email"},
		{"same rule id twice", func(s *evaluate.Settings) { s.Rules = []evaluate.Rule{rule("a", "p1"), rule("a", "p2")} }, "id"},
		{"rule without id", func(s *evaluate.Settings) { s.Rules = []evaluate.Rule{rule("", "p1")} }, "id"},
		{"unknown variant", func(s *evaluate.Settings) { s.Default.Variant = "gone" }, "gone"},
		{"wrong type", func(s *evaluate.Settings) { s.Variants["on"] = json.RawMessage(`"yes"`) }, "type"},
		{"no attribute", func(s *evaluate.Settings) {
			s.Rules = []evaluate.Rule{rule("a", "p1")}
			s.Rules[0].Conditions[0].Attribute = ""
		}, "attribute"},
		{"too many rules", func(s *evaluate.Settings) {
			for i := range maxRules + 1 {
				s.Rules = append(s.Rules, rule(strings.Repeat("a", i+1), "p1"))
			}
		}, "rules"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := onOff()
			tt.edit(&settings)
			err := validate(evaluate.Boolean, &settings)
			if tt.want == "" {
				if err != nil {
					t.Errorf("refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want a reason with %q", err, tt.want)
			}
		})
	}
}
