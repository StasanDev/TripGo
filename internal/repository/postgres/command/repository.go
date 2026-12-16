package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/StasanDev/avitoLabs/internal/infra/postgres/transaction/txkey"
)

const processedCommandsTable = "processed_commands"

type Repository struct {
	queryTimeout time.Duration
}

func NewRepository(queryTimeout time.Duration) *Repository {
	return &Repository{queryTimeout: queryTimeout}
}

func (r *Repository) LockAndFindTrip(ctx context.Context, commandID uuid.UUID) (uuid.UUID, bool, error) {
	tx, ok := txkey.FromContext(ctx)
	if !ok {
		return uuid.Nil, false, errors.New("lock processed command: transaction required")
	}
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	lockQuery, lockArgs, err := sq.Select().
		Column("pg_advisory_xact_lock(hashtextextended('trip.commands:' || ?::text, 0))", commandID.String()).
		PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("build processed command lock query: %w", err)
	}
	if _, err := tx.Exec(ctx, lockQuery, lockArgs...); err != nil {
		return uuid.Nil, false, fmt.Errorf("lock processed command: %w", err)
	}

	findQuery, findArgs, err := sq.Select("trip_id").From(processedCommandsTable).
		Where(sq.Eq{"command_id": commandID}).PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("build find processed command query: %w", err)
	}
	var tripID uuid.UUID
	err = tx.QueryRow(ctx, findQuery, findArgs...).Scan(&tripID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("find processed command: %w", err)
	}
	return tripID, true, nil
}

func (r *Repository) Reserve(ctx context.Context, commandID, tripID uuid.UUID) error {
	tx, ok := txkey.FromContext(ctx)
	if !ok {
		return errors.New("reserve processed command: transaction required")
	}
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	query, args, err := sq.Insert(processedCommandsTable).Columns("command_id", "trip_id").
		Values(commandID, tripID).PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return fmt.Errorf("build reserve processed command query: %w", err)
	}
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("reserve processed command: %w", err)
	}
	return nil
}
