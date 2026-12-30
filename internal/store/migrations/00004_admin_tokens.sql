-- +goose Up
CREATE TABLE admin_tokens (
    -- The history stores this name, so it must mean one token forever: revoked
    -- tokens keep their row, and the name cannot be used again.
    name text PRIMARY KEY CHECK (name ~ '^[a-z0-9][a-z0-9-]{0,62}$'),
    hash bytea NOT NULL UNIQUE CHECK (length(hash) = 32),
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz
);
-- Reading only. Otherwise a mistake in the running service could give a
-- stranger a token.
GRANT SELECT ON admin_tokens TO semaflag_service;

-- +goose Down
DROP TABLE admin_tokens;
