-- name: CreateProject :one
INSERT INTO projects (key) VALUES ($1) RETURNING id;

-- name: CreateEnvironment :exec
INSERT INTO environments (project_id, key) VALUES ($1, $2);

-- name: GetProjectID :one
SELECT id FROM projects WHERE key = $1;

-- name: CreateFlag :one
INSERT INTO flags (project_id, key, type, salt) VALUES ($1, $2, $3, $4) RETURNING id;

-- name: CreateFlagConfigs :execrows
-- A new flag starts off in every environment.
INSERT INTO flag_configs (flag_id, environment_id, settings)
SELECT sqlc.arg(flag_id), environments.id, sqlc.arg(settings)
FROM environments
WHERE environments.project_id = sqlc.arg(project_id);

-- name: LockFlagConfig :one
-- Others who want to change the same settings wait here until we are done.
SELECT flag_configs.flag_id, flag_configs.environment_id, flags.type, flags.salt,
       flag_configs.enabled, flag_configs.settings, flag_configs.version
FROM flag_configs
JOIN flags ON flags.id = flag_configs.flag_id
JOIN environments ON environments.id = flag_configs.environment_id
JOIN projects ON projects.id = flags.project_id
WHERE projects.key = sqlc.arg(project)
  AND environments.key = sqlc.arg(environment)
  AND flags.key = sqlc.arg(flag)
FOR UPDATE OF flag_configs;

-- name: UpdateFlagConfig :one
UPDATE flag_configs
SET enabled = $3, settings = $4, version = version + 1, updated_at = now()
WHERE flag_id = $1 AND environment_id = $2
RETURNING version;

-- name: AddAuditLog :exec
INSERT INTO audit_logs (actor, action, project, environment, flag, before, after)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListAuditLogs :many
SELECT id, at, actor, action, environment, before, after
FROM audit_logs
WHERE project = sqlc.arg(project) AND flag = sqlc.arg(flag)::text
ORDER BY id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListFlagConfigs :many
SELECT flag_configs.environment_id, flags.key, flags.type, flags.salt,
       flag_configs.enabled, flag_configs.settings, flag_configs.version
FROM flag_configs
JOIN flags ON flags.id = flag_configs.flag_id;
