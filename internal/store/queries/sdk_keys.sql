-- name: CreateSDKKey :one
INSERT INTO sdk_keys (environment_id, name, hash)
SELECT environments.id, sqlc.arg(name), sqlc.arg(hash)
FROM environments
JOIN projects ON projects.id = environments.project_id
WHERE projects.key = sqlc.arg(project) AND environments.key = sqlc.arg(environment)
RETURNING id;

-- name: RevokeSDKKey :one
-- Finds the key only while it still works, so the history gets one record.
UPDATE sdk_keys
SET revoked_at = now()
FROM environments, projects
WHERE sdk_keys.id = sqlc.arg(id)
  AND sdk_keys.revoked_at IS NULL
  AND environments.id = sdk_keys.environment_id
  AND projects.id = environments.project_id
RETURNING sdk_keys.name, projects.key AS project, environments.key AS environment;

-- name: ListWorkingSDKKeys :many
SELECT environment_id, hash FROM sdk_keys WHERE revoked_at IS NULL;
