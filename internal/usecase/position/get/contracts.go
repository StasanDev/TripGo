package get

import (
	"context"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

type (
	positionRepository interface {
		Get(ctx context.Context, tripID uuid.UUID) ([]trip.TripPosition, error)
	}

	tripRepository interface {
		GetTrip(ctx context.Context, id uuid.UUID) (trip.Trip, error)
	}
)
