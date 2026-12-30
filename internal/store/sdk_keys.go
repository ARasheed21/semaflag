package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ARasheed21/semaflag/internal/store/queries"
)

// KeyHash is what we keep of a key. A fast hash is safe here only because keys
// are 32 random bytes; a password would need a slow one.
type KeyHash [sha256.Size]byte

// HashKey prepares a key for saving or for looking it up.
func HashKey(key string) KeyHash { return sha256.Sum256([]byte(key)) }

// newKey makes a key from 32 random bytes, and the hash to save.
func newKey(prefix string) (string, KeyHash) {
	secret := make([]byte, 32)
	_, _ = rand.Read(secret) // never fails: Go stops the program instead
	key := prefix + base64.RawURLEncoding.EncodeToString(secret)
	return key, HashKey(key)
}

// sdkKeyPrefix lets people, and tools that search for leaked secrets, recognise
// the key.
const sdkKeyPrefix = "semaflag_sdk_"

// CreateSDKKey makes a key that reads the rules of one environment. The key is
// returned this one time and cannot be read again.
func (s *Store) CreateSDKKey(ctx context.Context, actor, project, environment, name string) (id, key string, err error) {
	key, hash := newKey(sdkKeyPrefix)

	err = s.change(ctx, func(q *queries.Queries) error {
		saved, err := q.CreateSDKKey(ctx, queries.CreateSDKKeyParams{
			Project: project, Environment: environment, Name: name, Hash: hash[:],
		})
		if err != nil {
			return err
		}
		id = saved.String()
		return addKeyLog(ctx, q, actor, "sdk_key.create", project, environment, id, name)
	})
	if err != nil {
		return "", "", err
	}
	return id, key, nil
}

// RevokeSDKKey stops a key from working. A key that is unknown or already
// revoked gives ErrNotFound.
func (s *Store) RevokeSDKKey(ctx context.Context, actor, id string) error {
	var parsed pgtype.UUID
	if err := parsed.Scan(id); err != nil {
		return ErrNotFound
	}
	return s.change(ctx, func(q *queries.Queries) error {
		key, err := q.RevokeSDKKey(ctx, parsed)
		if err != nil {
			return err
		}
		return addKeyLog(ctx, q, actor, "sdk_key.revoke", key.Project, key.Environment, parsed.String(), key.Name)
	})
}

func addKeyLog(ctx context.Context, q *queries.Queries, actor, action, project, environment, id, name string) error {
	details, err := json.Marshal(map[string]string{"id": id, "name": name})
	if err != nil {
		return err
	}
	return q.AddAuditLog(ctx, queries.AddAuditLogParams{
		Actor: actor, Action: action, Project: project, Environment: text(environment), After: details,
	})
}
