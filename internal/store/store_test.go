package store

import (
	"testing"

	"github.com/ARasheed21/semaflag/internal/testdb"
)

func TestMigrateTwiceThenRead(t *testing.T) {
	address := testdb.New(t)
	for range 2 {
		version, err := Migrate(t.Context(), address)
		if err != nil {
			t.Fatal(err)
		}
		if version != 3 {
			t.Fatalf("got version %d, want 3", version)
		}
	}

	db, err := Open(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	environments, err := db.Load(t.Context())
	if err != nil || len(environments) != 0 {
		t.Errorf("got %+v and error %v, want an empty list", environments, err)
	}
}

func TestDatabaseRefusesBadKeys(t *testing.T) {
	address := testdb.New(t)
	if _, err := Migrate(t.Context(), address); err != nil {
		t.Fatal(err)
	}
	db, err := Open(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, key := range []string{"", "Shop", "-shop", "my shop", "person@example.com"} {
		if _, err := db.pool.Exec(t.Context(), "INSERT INTO projects (key) VALUES ($1)", key); err == nil {
			t.Errorf("the key %q was accepted", key)
		}
	}
}
