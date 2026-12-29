-- +goose Up
CREATE TABLE flags (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL REFERENCES projects (id),
    key text NOT NULL CHECK (key ~ '^[a-z0-9][a-z0-9-]{0,62}$'),
    type text NOT NULL CHECK (type IN ('boolean', 'string', 'json')),
    -- Never changes, because a new salt would reshuffle everyone in a rollout.
    salt text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, key)
);

CREATE TABLE flag_configs (
    flag_id uuid NOT NULL REFERENCES flags (id),
    environment_id uuid NOT NULL REFERENCES environments (id),
    enabled boolean NOT NULL DEFAULT false,
    settings jsonb NOT NULL,
    version bigint NOT NULL DEFAULT 1,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (flag_id, environment_id)
);

CREATE TABLE audit_logs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at timestamptz NOT NULL DEFAULT now(),
    actor text NOT NULL CHECK (actor <> ''),
    action text NOT NULL,
    -- Names, not references, so a record still reads the same years later.
    project text NOT NULL,
    environment text,
    flag text,
    before jsonb,
    after jsonb
);
CREATE INDEX audit_logs_flag ON audit_logs (project, flag, id);

-- The running service uses a login that belongs to this role. It can add
-- history, but the database refuses to let it change or delete any.
-- +goose StatementBegin
DO $$
BEGIN
    CREATE ROLE semaflag_service NOLOGIN;
EXCEPTION
    -- Roles belong to the whole server, so another database may have made it.
    WHEN duplicate_object OR unique_violation THEN NULL;
END
$$;
-- +goose StatementEnd
GRANT SELECT, INSERT, UPDATE ON projects, environments, flags, flag_configs TO semaflag_service;
GRANT SELECT, INSERT ON audit_logs TO semaflag_service;

-- +goose Down
DROP TABLE audit_logs;
DROP TABLE flag_configs;
DROP TABLE flags;
REVOKE ALL ON projects, environments FROM semaflag_service;
