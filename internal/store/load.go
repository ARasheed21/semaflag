package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ARasheed21/semaflag/internal/evaluate"
)

// Environment is everything that applications need from one environment.
type Environment struct {
	Project, Name string
	Flags         map[string]SavedFlag
	// Keys are the hashes of the SDK keys that still work.
	Keys []KeyHash
}

// SavedFlag is one flag as it is saved for one environment.
type SavedFlag struct {
	// Version grows with every change, so the newer of two copies is known.
	Version  int64
	Type     evaluate.ValueType
	Salt     string
	Enabled  bool
	Settings json.RawMessage
}

// Load reads every environment as it was at a single moment, so a change that
// is saved meanwhile is either completely in the result or not at all.
func (s *Store) Load(ctx context.Context) ([]Environment, error) {
	var environments []Environment
	oneMoment := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, oneMoment, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		rows, err := q.ListEnvironments(ctx)
		if err != nil {
			return err
		}
		environments = make([]Environment, len(rows))
		byID := make(map[pgtype.UUID]*Environment, len(rows))
		for i, row := range rows {
			environments[i] = Environment{Project: row.Project, Name: row.Environment, Flags: map[string]SavedFlag{}}
			byID[row.ID] = &environments[i]
		}

		flags, err := q.ListFlagConfigs(ctx)
		if err != nil {
			return err
		}
		for _, flag := range flags {
			byID[flag.EnvironmentID].Flags[flag.Key] = SavedFlag{
				Version: flag.Version, Type: evaluate.ValueType(flag.Type), Salt: flag.Salt, Enabled: flag.Enabled, Settings: flag.Settings,
			}
		}

		keys, err := q.ListWorkingSDKKeys(ctx)
		if err != nil {
			return err
		}
		for _, key := range keys {
			environment := byID[key.EnvironmentID]
			environment.Keys = append(environment.Keys, KeyHash(key.Hash))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("load the rules: %w", err)
	}
	return environments, nil
}
