package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ARasheed21/semaflag/internal/testdb"
)

// openAsOwner gives a store with the rights of the token command, and the
// address of its database.
func openAsOwner(t *testing.T) (*Store, string) {
	t.Helper()
	address := testdb.New(t)
	if _, err := Migrate(t.Context(), address); err != nil {
		t.Fatal(err)
	}
	db, err := Open(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db, address
}

func TestAdminTokens(t *testing.T) {
	db, _ := openAsOwner(t)
	token, err := db.CreateAdminToken(t.Context(), "ahmed")
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.CreateAdminToken(t.Context(), "sara")
	if err != nil {
		t.Fatal(err)
	}
	if token == second || !strings.HasPrefix(token, adminTokenPrefix) || len(token) != len(adminTokenPrefix)+43 {
		t.Error("a token must be new and hold 32 random bytes")
	}

	var row string
	var hash []byte
	err = db.pool.QueryRow(t.Context(),
		"SELECT row_to_json(admin_tokens)::text, hash FROM admin_tokens WHERE name = 'ahmed'").Scan(&row, &hash)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(row, strings.TrimPrefix(token, adminTokenPrefix)) || KeyHash(hash) != HashKey(token) {
		t.Error("only the hash of the token may be saved")
	}

	if _, err := db.CreateAdminToken(t.Context(), "ahmed"); !errors.Is(err, ErrExists) {
		t.Errorf("a name in use gave %v, want ErrExists", err)
	}
	if err := db.RevokeAdminToken(t.Context(), "ahmed"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ahmed", "unknown"} {
		if err := db.RevokeAdminToken(t.Context(), name); !errors.Is(err, ErrNotFound) {
			t.Errorf("revoking %s gave %v, want ErrNotFound", name, err)
		}
	}
	if _, err := db.CreateAdminToken(t.Context(), "ahmed"); !errors.Is(err, ErrExists) {
		t.Errorf("a revoked name gave %v, want ErrExists", err)
	}

	var revoked, working int
	err = db.pool.QueryRow(t.Context(), `
		SELECT count(*) FILTER (WHERE name = 'ahmed' AND created_at < revoked_at),
			count(*) FILTER (WHERE name = 'sara' AND revoked_at IS NULL)
		FROM admin_tokens`).Scan(&revoked, &working)
	if err != nil || revoked != 1 || working != 1 {
		t.Errorf("got %d revoked, %d working and error %v, want 1 and 1", revoked, working, err)
	}
}

func TestAdminTokenNeedsAValidName(t *testing.T) {
	db, _ := openAsOwner(t)
	for _, name := range []string{"", "Ahmed", "me@example.com"} {
		var refused *InvalidError
		if _, err := db.CreateAdminToken(t.Context(), name); !errors.As(err, &refused) {
			t.Errorf("the name %q gave %v, want InvalidError", name, err)
		}
	}
}

// A mistake in the running service must not be able to hand out a token.
func TestServiceCannotChangeAdminTokens(t *testing.T) {
	owner, address := openAsOwner(t)
	if _, err := owner.CreateAdminToken(t.Context(), "ahmed"); err != nil {
		t.Fatal(err)
	}
	service, err := Open(t.Context(), address+"&role=semaflag_service")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)

	_, createErr := service.CreateAdminToken(t.Context(), "stranger")
	_, deleteErr := service.pool.Exec(t.Context(), "DELETE FROM admin_tokens")
	for action, err := range map[string]error{
		"create": createErr,
		"revoke": service.RevokeAdminToken(t.Context(), "ahmed"),
		"delete": deleteErr,
	} {
		var refused *pgconn.PgError
		if !errors.As(err, &refused) || refused.Code != "42501" { // insufficient_privilege
			t.Errorf("%s gave %v, want permission denied", action, err)
		}
	}

	var name string
	if err := service.pool.QueryRow(t.Context(), "SELECT name FROM admin_tokens").Scan(&name); err != nil || name != "ahmed" {
		t.Errorf("reading gave %q and error %v", name, err)
	}
}
