package get

import (
	"context"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

type (
	positionRepository interface {
		List(ctx context.Context, tripID uuid.UUID, filter trip.PositionFilter) ([]trip.TripPosition, error)
	}

	tripRepository interface {
		GetTrip(ctx context.Context, id uuid.UUID) (trip.Trip, error)
	}
)
