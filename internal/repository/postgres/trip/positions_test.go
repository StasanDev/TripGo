//go:build integration

package repository_test

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	positionrepo "github.com/StasanDev/avitoLabs/internal/repository/postgres/position"
	positioncreate "github.com/StasanDev/avitoLabs/internal/usecase/position/create"
)

func (s *RepositorySuite) TestSavePositionUpdatesLastActivityAndRollsBackOnInsertError() {
	t := s.T()
	ctx := t.Context()
	testTrip := newTestTrip(t)
	s.Require().NoError(s.tripRepo.CreateTrip(ctx, testTrip))

	positionRepo := positionrepo.NewPositionRepository(s.infra.Pool, 3*time.Second)
	service := positioncreate.NewService(positionRepo, s.tripRepo, s.infra.TxManager, positionSideEffects{}, positionSideEffects{})
	latest := testTrip.StartedAt.Add(2 * time.Minute)
	input := trip.TripPositionInput{Coordinates: testTrip.StartPoint, RecordedAt: latest}
	assertLastPositionAt := func() {
		var got time.Time
		err := s.infra.Pool.QueryRow(ctx, `SELECT last_position_at FROM trips WHERE id = $1`, testTrip.ID).Scan(&got)
		s.Require().NoError(err)
		s.Equal(latest.UTC(), got.UTC())
	}

	saved, err := service.Create(ctx, testTrip.ID, input)
	s.Require().NoError(err)
	assertLastPositionAt()

	input.RecordedAt = latest.Add(-time.Minute)
	late, err := service.Create(ctx, testTrip.ID, input)
	s.Require().NoError(err)
	assertLastPositionAt()

	// Force the next INSERT to reuse an existing primary key after it updates the trip.
	_, err = s.infra.Pool.Exec(ctx, `SELECT setval(pg_get_serial_sequence('trip_positions', 'id'), $1, false)`, saved.ID)
	s.Require().NoError(err)
	input.RecordedAt = latest.Add(time.Minute)
	_, err = service.Create(ctx, testTrip.ID, input)
	var pgErr *pgconn.PgError
	s.Require().ErrorAs(err, &pgErr)
	s.Equal("23505", pgErr.Code)
	s.Equal("trip_positions_pkey", pgErr.ConstraintName)
	assertLastPositionAt()

	positions, err := positionRepo.Get(ctx, testTrip.ID)
	s.Require().NoError(err)
	s.Require().Len(positions, 2)
	s.ElementsMatch([]int64{saved.ID, late.ID}, []int64{positions[0].ID, positions[1].ID})
}

type positionSideEffects struct{}

func (positionSideEffects) Cancel(uuid.UUID) bool                    { return false }
func (positionSideEffects) PositionSaved(context.Context)            {}
func (positionSideEffects) PositionRequestCancelled(context.Context) {}
