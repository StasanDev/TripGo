package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	repository "github.com/StasanDev/avitoLabs/internal/repository/postgres"
)

const (
	tripPositionsTable = "trip_positions"
	recordedAtColumn   = "recorded_at"
)

var queryPosCols = []string{
	"id", "trip_id", "latitude", "longitude", recordedAtColumn,
}

type PositionRepository struct {
	pool         *pgxpool.Pool
	queryTimeout time.Duration
}

func NewPositionRepository(pool *pgxpool.Pool, queryTimeout time.Duration) *PositionRepository {
	return &PositionRepository{
		pool:         pool,
		queryTimeout: queryTimeout,
	}
}

func (r *PositionRepository) Create(ctx context.Context, pos trip.TripPosition) (trip.TripPosition, error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	cols := queryPosCols[1:]
	query, args, err := sq.
		Insert(tripPositionsTable).
		Columns(cols...).
		Values(pos.TripID,
			pos.Coordinates.Latitude,
			pos.Coordinates.Longitude,
			pos.RecordedAt,
		).Suffix("RETURNING " + strings.Join(queryPosCols, ", ")).
		PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return trip.TripPosition{}, fmt.Errorf("build create trip position: %w", err)
	}

	row := repository.Executor(ctx, r.pool).QueryRow(ctx, query, args...)
	posOut, err := scanPos(row)
	if err != nil {
		return trip.TripPosition{}, fmt.Errorf("failed to scan trip position: %w", err)
	}
	return posOut, nil
}

func (r *PositionRepository) Get(ctx context.Context, tripID uuid.UUID) ([]trip.TripPosition, error) {
	return r.List(ctx, tripID, trip.PositionFilter{})
}

func (r *PositionRepository) List(ctx context.Context, tripID uuid.UUID, filter trip.PositionFilter) ([]trip.TripPosition, error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	statement := sq.
		Select(queryPosCols...).
		From(tripPositionsTable).
		Where(sq.Eq{
			"trip_id": tripID,
		}).OrderBy(recordedAtColumn, "id")
	if filter.From != nil {
		from := filter.From.Truncate(time.Microsecond)
		if from.Before(*filter.From) {
			from = from.Add(time.Microsecond)
		}
		statement = statement.Where(sq.GtOrEq{recordedAtColumn: from})
	}
	if filter.To != nil {
		statement = statement.Where(sq.LtOrEq{recordedAtColumn: filter.To.Truncate(time.Microsecond)})
	}
	if filter.Limit > 0 {
		statement = statement.Limit(uint64(filter.Limit))
	}
	query, args, err := statement.PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return []trip.TripPosition{}, fmt.Errorf("build get trip position list: %w", err)
	}

	rows, err := repository.Executor(ctx, r.pool).Query(ctx, query, args...)
	if err != nil {
		return []trip.TripPosition{}, fmt.Errorf("failed to get trip position list %w", err)
	}
	defer rows.Close()

	list, err := scanList(rows)
	if err != nil {
		return []trip.TripPosition{}, fmt.Errorf("failed to scan trip position list %w", err)
	}
	return list, nil
}
