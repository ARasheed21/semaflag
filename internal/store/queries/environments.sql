-- name: ListEnvironments :many
SELECT environments.id, projects.key AS project, environments.key AS environment
FROM environments
JOIN projects ON projects.id = environments.project_id
ORDER BY projects.key, environments.key;
