package get

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

func (s *Service) Get(ctx context.Context, tripID uuid.UUID) ([]trip.TripPosition, error) {
	return s.List(ctx, tripID, trip.PositionFilter{})
}

func (s *Service) List(ctx context.Context, tripID uuid.UUID, filter trip.PositionFilter) ([]trip.TripPosition, error) {
	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		return nil, &trip.ValidationError{Field: "to", Reason: "must be on or after from"}
	}
	if filter.Limit < 0 {
		return nil, &trip.ValidationError{Field: "limit", Reason: "must be greater than or equal to zero"}
	}
	if _, err := s.tripRepository.GetTrip(ctx, tripID); err != nil {
		return nil, fmt.Errorf("get trip before listing positions: %w", err)
	}
	return s.positionRepository.List(ctx, tripID, filter)
}
