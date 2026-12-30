package store

import (
	"context"

	"github.com/ARasheed21/semaflag/internal/store/queries"
)

// adminTokenPrefix differs from the SDK key's, so that nobody mistakes a token
// that can change every flag for a key that only reads.
const adminTokenPrefix = "semaflag_admin_"

// CreateAdminToken makes a token that can change every flag. The token is
// returned this one time and cannot be read again. A name that was ever used
// gives ErrExists, even if its token is revoked.
//
// The store must be opened with the login that owns the tables. The running
// service's login is refused by the database.
func (s *Store) CreateAdminToken(ctx context.Context, name string) (string, error) {
	token, hash := newKey(adminTokenPrefix)
	err := s.change(ctx, func(q *queries.Queries) error {
		return q.CreateAdminToken(ctx, queries.CreateAdminTokenParams{Name: name, Hash: hash[:]})
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// RevokeAdminToken stops a token from working. A name that is unknown or
// already revoked gives ErrNotFound. It needs the same login as creating.
func (s *Store) RevokeAdminToken(ctx context.Context, name string) error {
	return s.change(ctx, func(q *queries.Queries) error {
		_, err := q.RevokeAdminToken(ctx, name)
		return err
	})
}
