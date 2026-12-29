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
		if version != 1 {
			t.Fatalf("got version %d, want 1", version)
		}
	}

	db, err := Open(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.pool.Exec(t.Context(), `
		WITH project AS (INSERT INTO projects (key) VALUES ('shop') RETURNING id)
		INSERT INTO environments (project_id, key)
		SELECT id, unnest(ARRAY['production', 'development']) FROM project`)
	if err != nil {
		t.Fatal(err)
	}

	environments, err := db.Environments(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(environments) != 2 || environments[0].Project != "shop" ||
		environments[0].Environment != "development" || environments[1].Environment != "production" {
		t.Errorf("got %+v", environments)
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
