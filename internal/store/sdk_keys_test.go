package store

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// PRD requirement R9.
func TestSDKKeys(t *testing.T) {
	db := openWithFlag(t)
	id, key, err := db.CreateSDKKey(t.Context(), "ahmed", "shop", "production", "marketplace")
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := db.CreateSDKKey(t.Context(), "ahmed", "shop", "production", "marketplace")
	if err != nil {
		t.Fatal(err)
	}
	if key == second || len(key) != len(sdkKeyPrefix)+43 {
		t.Error("a key must be new and hold 32 random bytes")
	}

	keys := func() map[string][]KeyHash {
		environments, err := db.Load(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		found := map[string][]KeyHash{}
		for _, environment := range environments {
			found[environment.Name] = environment.Keys
		}
		return found
	}
	if got := keys(); len(got["production"]) != 2 || len(got["development"]) != 0 {
		t.Errorf("got %v, want both keys in production only", got)
	}

	if err := db.RevokeSDKKey(t.Context(), "sara", id); err != nil {
		t.Fatal(err)
	}
	if got := keys()["production"]; len(got) != 1 || got[0] != HashKey(second) {
		t.Error("revoking one key must leave exactly the other")
	}
	for _, unknown := range []string{id, "not-an-id", "00000000-0000-0000-0000-000000000000"} {
		if err := db.RevokeSDKKey(t.Context(), "sara", unknown); !errors.Is(err, ErrNotFound) {
			t.Errorf("revoking %s gave %v, want ErrNotFound", unknown, err)
		}
	}

	var records string
	err = db.pool.QueryRow(t.Context(), `
		SELECT string_agg(concat_ws(' ', actor, action, environment, after ->> 'name'), ', ' ORDER BY id)
		FROM audit_logs WHERE action LIKE 'sdk_key.%'`).Scan(&records)
	want := "ahmed sdk_key.create production marketplace, ahmed sdk_key.create production marketplace, " +
		"sara sdk_key.revoke production marketplace"
	if err != nil || records != want {
		t.Errorf("got history %q and error %v", records, err)
	}
}

func TestSDKKeyIsNeverSaved(t *testing.T) {
	db := openWithFlag(t)
	_, key, err := db.CreateSDKKey(t.Context(), "ahmed", "shop", "production", "marketplace")
	if err != nil {
		t.Fatal(err)
	}
	var saved []byte
	err = db.pool.QueryRow(t.Context(), `
		SELECT convert_to(string_agg(row_to_json(sdk_keys)::text, '') ||
			(SELECT string_agg(row_to_json(audit_logs)::text, '') FROM audit_logs), 'UTF8')
		FROM sdk_keys`).Scan(&saved)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(saved, []byte(strings.TrimPrefix(key, sdkKeyPrefix))) {
		t.Error("the key was saved")
	}
}

func TestSDKKeyNeedsARealEnvironmentAndName(t *testing.T) {
	db := openWithFlag(t)
	if _, _, err := db.CreateSDKKey(t.Context(), "ahmed", "shop", "staging", "marketplace"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown environment gave %v, want ErrNotFound", err)
	}
	var refused *InvalidError
	if _, _, err := db.CreateSDKKey(t.Context(), "ahmed", "shop", "production", "me@example.com"); !errors.As(err, &refused) {
		t.Errorf("an email as name gave %v, want InvalidError", err)
	}
}
