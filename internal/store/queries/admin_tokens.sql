-- name: CreateAdminToken :exec
INSERT INTO admin_tokens (name, hash) VALUES ($1, $2);

-- name: RevokeAdminToken :one
-- Finds the token only while it still works, so the first date is kept.
UPDATE admin_tokens SET revoked_at = now()
WHERE name = $1 AND revoked_at IS NULL
RETURNING name;
