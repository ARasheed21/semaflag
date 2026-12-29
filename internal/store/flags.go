package store

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ARasheed21/semaflag/internal/evaluate"
	"github.com/ARasheed21/semaflag/internal/store/queries"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExists   = errors.New("already exists")
	// ErrConflict means that someone else saved first. Nothing was changed.
	ErrConflict = errors.New("changed by someone else")
)

// Every project starts with these two.
var firstEnvironments = []string{"development", "production"}

// FlagRef names one flag in one environment.
type FlagRef struct{ Project, Environment, Flag string }

// State is what a flag is set to in one environment. The history keeps it from
// before and after each change.
type State struct {
	Version int64 `json:"version"`
	Enabled bool  `json:"enabled"`
	// Settings stays encoded, so that a flag can be stopped even if this
	// version of the service cannot read its settings.
	Settings json.RawMessage `json:"settings"`
}

// Change is one record of the history. Before is empty for a new flag.
type Change struct {
	ID            int64
	At            time.Time
	Actor, Action string
	Environment   string
	Before, After json.RawMessage
}

// CreateProject adds a project with a development and a production environment.
func (s *Store) CreateProject(ctx context.Context, actor, key string) error {
	return s.change(ctx, func(q *queries.Queries) error {
		id, err := q.CreateProject(ctx, key)
		if err != nil {
			return err
		}
		for _, environment := range firstEnvironments {
			err := q.CreateEnvironment(ctx, queries.CreateEnvironmentParams{ProjectID: id, Key: environment})
			if err != nil {
				return err
			}
		}
		return q.AddAuditLog(ctx, queries.AddAuditLogParams{Actor: actor, Action: "project.create", Project: key})
	})
}

// CreateFlag adds a flag that is off in every environment.
func (s *Store) CreateFlag(ctx context.Context, actor, project, key string, valueType evaluate.ValueType, settings evaluate.Settings) error {
	encoded, err := encode(valueType, settings)
	if err != nil {
		return err
	}
	after, err := json.Marshal(State{Version: 1, Settings: encoded})
	if err != nil {
		return err
	}
	return s.change(ctx, func(q *queries.Queries) error {
		projectID, err := q.GetProjectID(ctx, project)
		if err != nil {
			return err
		}
		flagID, err := q.CreateFlag(ctx, queries.CreateFlagParams{
			ProjectID: projectID, Key: key, Type: string(valueType), Salt: rand.Text(),
		})
		if err != nil {
			return err
		}
		_, err = q.CreateFlagConfigs(ctx, queries.CreateFlagConfigsParams{
			FlagID: flagID, ProjectID: projectID, Settings: encoded,
		})
		if err != nil {
			return err
		}
		return q.AddAuditLog(ctx, queries.AddAuditLogParams{
			Actor: actor, Action: "flag.create", Project: project, Flag: text(key), After: after,
		})
	})
}

// UpdateFlag replaces the settings, if version is still the newest one, and
// returns the new version.
func (s *Store) UpdateFlag(ctx context.Context, actor string, ref FlagRef, version int64, enabled bool, settings evaluate.Settings) (int64, error) {
	return s.changeFlag(ctx, actor, "flag.update", ref, func(current State, valueType evaluate.ValueType) (State, error) {
		if current.Version != version {
			return State{}, ErrConflict
		}
		encoded, err := encode(valueType, settings)
		return State{Enabled: enabled, Settings: encoded}, err
	})
}

// StopFlag turns the flag off and returns its version. It never reports a
// conflict: in an emergency, off is right whatever someone else just saved.
func (s *Store) StopFlag(ctx context.Context, actor string, ref FlagRef) (int64, error) {
	return s.changeFlag(ctx, actor, "flag.stop", ref, func(current State, _ evaluate.ValueType) (State, error) {
		if !current.Enabled {
			return State{}, errUnchanged
		}
		return State{Enabled: false, Settings: current.Settings}, nil
	})
}

// errUnchanged ends a change early when there is nothing to save.
var errUnchanged = errors.New("nothing to change")

// changeFlag waits for its turn, lets decide choose the new state, and saves it
// together with its history record.
func (s *Store) changeFlag(ctx context.Context, actor, action string, ref FlagRef,
	decide func(State, evaluate.ValueType) (State, error),
) (int64, error) {
	var version int64
	err := s.change(ctx, func(q *queries.Queries) error {
		row, err := q.LockFlagConfig(ctx, queries.LockFlagConfigParams(ref))
		if err != nil {
			return err
		}
		current := State{Version: row.Version, Enabled: row.Enabled, Settings: row.Settings}
		version = current.Version

		next, err := decide(current, evaluate.ValueType(row.Type))
		if err != nil {
			return err
		}
		next.Version, err = q.UpdateFlagConfig(ctx, queries.UpdateFlagConfigParams{
			FlagID: row.FlagID, EnvironmentID: row.EnvironmentID,
			Enabled: next.Enabled, Settings: next.Settings,
		})
		if err != nil {
			return err
		}
		version = next.Version

		before, err := json.Marshal(current)
		if err != nil {
			return err
		}
		after, err := json.Marshal(next)
		if err != nil {
			return err
		}
		return q.AddAuditLog(ctx, queries.AddAuditLogParams{
			Actor: actor, Action: action, Project: ref.Project,
			Environment: text(ref.Environment), Flag: text(ref.Flag),
			Before: before, After: after,
		})
	})
	if errors.Is(err, errUnchanged) {
		return version, nil
	}
	if err != nil {
		return 0, err
	}
	return version, nil
}

// History lists the newest changes of a flag first, from every environment.
func (s *Store) History(ctx context.Context, project, flag string, limit int32) ([]Change, error) {
	rows, err := s.queries.ListAuditLogs(ctx, queries.ListAuditLogsParams{Project: project, Flag: flag, MaxRows: limit})
	if err != nil {
		return nil, err
	}
	changes := make([]Change, len(rows))
	for i, row := range rows {
		changes[i] = Change{
			ID: row.ID, At: row.At.Time, Actor: row.Actor, Action: row.Action,
			Environment: row.Environment.String, Before: row.Before, After: row.After,
		}
	}
	return changes, nil
}

// change runs work in one transaction: everything in it is saved, or nothing.
func (s *Store) change(ctx context.Context, work func(*queries.Queries) error) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return work(s.queries.WithTx(tx))
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var refused *pgconn.PgError
	if errors.As(err, &refused) {
		switch refused.Code {
		case "23505": // unique_violation
			return ErrExists
		case "23514": // check_violation
			return invalid("names use a to z, 0 to 9 and -, up to 63 characters")
		}
	}
	return err
}

// encode checks the settings and prepares them for saving.
func encode(valueType evaluate.ValueType, settings evaluate.Settings) (json.RawMessage, error) {
	if err := validate(valueType, &settings); err != nil {
		return nil, err
	}
	if settings.Rules == nil {
		settings.Rules = []evaluate.Rule{} // an empty list, not null
	}
	encoded, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxSettingsBytes {
		return nil, invalid("the settings are larger than %d KB", maxSettingsBytes/1024)
	}
	return encoded, nil
}

func text(value string) pgtype.Text { return pgtype.Text{String: value, Valid: true} }
