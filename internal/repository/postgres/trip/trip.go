package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	"github.com/StasanDev/avitoLabs/internal/model"
	repository "github.com/StasanDev/avitoLabs/internal/repository/postgres"
)

var tripInsertCols = []string{
	"id", "user_id", "driver_id", "start_latitude", "start_longitude",
	"end_latitude", "end_longitude", "price", statusColumn,
	"started_at", "finished_at",
}

var tripReadCols = append(slices.Clone(tripInsertCols), "last_position_at")

const (
	tripsTable              = "trips"
	tripStatusHistoryTable  = "trip_status_history"
	driverActiveUniqueIndex = "trips_driver_active_uidx"
	statusColumn            = "status"
)

type TripRepository struct {
	pool               *pgxpool.Pool
	queryTimeout       time.Duration
	positionStaleAfter time.Duration
}

func NewTripRepository(pool *pgxpool.Pool, queryTimeout, positionStaleAfter time.Duration) *TripRepository {
	return &TripRepository{
		pool:               pool,
		queryTimeout:       queryTimeout,
		positionStaleAfter: positionStaleAfter,
	}
}

func (r *TripRepository) CreateTrip(ctx context.Context, tripInp trip.Trip) error {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	query, args, err := sq.
		Insert(tripsTable).Columns(tripInsertCols...).
		Values(
			tripInp.ID, tripInp.UserID, tripInp.DriverID,
			tripInp.StartPoint.Latitude, tripInp.StartPoint.Longitude,
			tripInp.EndPoint.Latitude, tripInp.EndPoint.Longitude,
			tripInp.Price, tripInp.Status, tripInp.StartedAt, tripInp.FinishedAt,
		).PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return fmt.Errorf("build create trip: %w", err)
	}

	if _, err := repository.Executor(ctx, r.pool).Exec(ctx, query, args...); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == driverActiveUniqueIndex {
			return trip.ErrDriverBusy
		}
		return fmt.Errorf("insert trip: %w", err)
	}

	return nil
}

//nolint:unparam // Юзкейсы используют возвращённую поездку через интерфейсы репозитория.
func (r *TripRepository) GetTrip(ctx context.Context, id uuid.UUID) (trip.Trip, error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	query, args, err := sq.
		Select(tripReadCols...).From(tripsTable).
		Where(sq.Eq{
			"id": id,
		}).PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return trip.Trip{}, fmt.Errorf("build get trip: %w", err)
	}

	row := repository.Executor(ctx, r.pool).QueryRow(ctx, query, args...)
	tripOut, err := scanTrip(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return trip.Trip{}, trip.ErrTripNotFound
		}
		return trip.Trip{}, fmt.Errorf("get trip: %w", err)
	}
	return tripOut, nil
}

func (r *TripRepository) FinishTrip(ctx context.Context, id uuid.UUID, at time.Time) (trip.Trip, error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	query, args, err := sq.Update(tripsTable).SetMap(map[string]interface{}{
		statusColumn:  trip.TripStatusCompleted,
		"finished_at": at,
		"updated_at":  at,
	}).Where(sq.Eq{
		"id":         id,
		statusColumn: trip.TripStatusActive,
	}).Suffix("RETURNING " + strings.Join(tripReadCols, ", ")).
		PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return trip.Trip{}, fmt.Errorf("build finish trip: %w", err)
	}

	row := repository.Executor(ctx, r.pool).QueryRow(ctx, query, args...)
	tripOut, err := scanTrip(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			_, err := r.GetTrip(ctx, id)
			if errors.Is(err, trip.ErrTripNotFound) {
				return trip.Trip{}, trip.ErrTripNotFound
			}
			if err != nil {
				return trip.Trip{}, fmt.Errorf("check trip after unsuccessful finish: %w", err)
			}
			return trip.Trip{}, trip.ErrTripCompleted
		}
		return trip.Trip{}, fmt.Errorf("finish trip: %w", err)
	}
	return tripOut, nil
}

func (r *TripRepository) UpdateLastPositionAt(ctx context.Context, tripID uuid.UUID, recordedAt time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	query, args, err := sq.Update(tripsTable).
		Set("last_position_at", sq.Expr("GREATEST(last_position_at, ?)", recordedAt)).
		Where(sq.Eq{
			"id":         tripID,
			statusColumn: trip.TripStatusActive,
		}).PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return fmt.Errorf("build last position at: %w", err)
	}

	tag, err := repository.Executor(ctx, r.pool).Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update last position at: %w", err)
	}

	if tag.RowsAffected() == 0 {
		if _, err := r.GetTrip(ctx, tripID); err != nil {
			return err
		}
		return trip.ErrTripCompleted
	}
	return nil
}

func (r *TripRepository) ListStaleTrips(ctx context.Context, after *model.StaleTripCursor, limit int) ([]model.StaleTrip, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("stale trip batch size must be positive: %d", limit)
	}

	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	lastActivity := "COALESCE(last_position_at, started_at)"
	batch := sq.
		Select("id", "driver_id", lastActivity+" AS last_activity_at").
		From(tripsTable).
		Where("status = 'active'").
		Where(lastActivity+" < now() - (?::double precision * INTERVAL '1 second')", r.positionStaleAfter.Seconds()).
		OrderBy(lastActivity+" ASC", "id ASC").
		Limit(uint64(limit))
	if after != nil {
		batch = batch.Where("("+lastActivity+", id) > (?, ?)", after.LastActivityAt, after.TripID)
	}
	query, args, err := batch.PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		return nil, fmt.Errorf("build list stale trip: %w", err)
	}

	rows, err := repository.Executor(ctx, r.pool).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get list stale trip: %w", err)
	}
	defer rows.Close()

	list, err := scanStaleTripList(rows)
	if err != nil {
		return nil, fmt.Errorf("failed to scan list stale trip: %w", err)
	}
	return list, nil
}
