package get

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

func (s *Service) Get(ctx context.Context, tripID uuid.UUID) ([]trip.TripPosition, error) {
	if _, err := s.tripRepository.GetTrip(ctx, tripID); err != nil {
		return nil, fmt.Errorf("get trip before listing positions: %w", err)
	}
	return s.positionRepository.Get(ctx, tripID)
}
