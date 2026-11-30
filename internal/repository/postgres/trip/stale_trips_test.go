//go:build integration

package repository_test

import (
	"time"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/model"
)

func (s *RepositorySuite) TestListStaleTripsContinuesAcrossEqualActivityTimes() {
	t := s.T()
	ctx := t.Context()
	var now time.Time
	s.Require().NoError(s.infra.Pool.QueryRow(ctx, "SELECT date_trunc('second', now())").Scan(&now))
	activityAt := now.Add(-2 * time.Minute)

	ids := [...]uuid.UUID{{15: 1}, {15: 2}, {15: 3}}
	for i := len(ids) - 1; i >= 0; i-- {
		trip := newTestTrip(t)
		trip.ID = ids[i]
		trip.StartedAt = activityAt
		s.Require().NoError(s.tripRepo.CreateTrip(ctx, trip))
	}
	s.Require().NoError(s.tripRepo.UpdateLastPositionAt(ctx, ids[1], activityAt))

	fresh := newTestTrip(t)
	fresh.StartedAt = activityAt
	s.Require().NoError(s.tripRepo.CreateTrip(ctx, fresh))
	s.Require().NoError(s.tripRepo.UpdateLastPositionAt(ctx, fresh.ID, now))
	completed := newTestTrip(t)
	completed.StartedAt = activityAt
	s.Require().NoError(s.tripRepo.CreateTrip(ctx, completed))
	_, err := s.tripRepo.FinishTrip(ctx, completed.ID, now)
	s.Require().NoError(err)

	first, err := s.tripRepo.ListStaleTrips(ctx, nil, 2)
	s.Require().NoError(err)
	s.Require().Len(first, 2)
	s.Equal(ids[0], first[0].TripID)
	s.Equal(ids[1], first[1].TripID)
	s.True(activityAt.Equal(first[1].LastActivityAt))

	after := model.StaleTripCursor{LastActivityAt: first[1].LastActivityAt, TripID: first[1].TripID}
	second, err := s.tripRepo.ListStaleTrips(ctx, &after, 2)
	s.Require().NoError(err)
	s.Require().Len(second, 1)
	s.Equal(ids[2], second[0].TripID)
}
