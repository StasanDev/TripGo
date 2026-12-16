package create

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

func (s *Service) Create(ctx context.Context, tripId uuid.UUID, input trip.TripPositionInput) (trip.TripPosition, error) {
	pos, err := trip.NewPosition(input, tripId)
	if err != nil {
		return trip.TripPosition{}, fmt.Errorf("create position: %w", err)
	}

	var posOut trip.TripPosition
	err = s.txManager.Do(ctx, func(txCtx context.Context) error {
		err := s.tripRepo.UpdateLastPositionAt(txCtx, tripId, pos.RecordedAt)
		if err != nil {
			return fmt.Errorf("update last position %w", err)
		}
		posOut, err = s.posRepo.Create(txCtx, pos)
		if err != nil {
			return fmt.Errorf("create trip positon %w", err)
		}
		return nil
	})
	if err != nil {
		return trip.TripPosition{}, err
	}
	if s.publisher != nil {
		s.publisher.Publish(posOut)
	}
	if s.pendingRequests.Cancel(tripId) {
		s.metrics.PositionRequestCancelled(ctx)
	}
	s.metrics.PositionSaved(ctx)
	return posOut, nil
}
