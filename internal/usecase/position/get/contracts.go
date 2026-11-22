package get

import (
	"context"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	"github.com/google/uuid"
)

type (
	positionRepository interface {
		Get(ctx context.Context, tripID uuid.UUID) ([]trip.TripPosition, error)
	}

	tripRepository interface {
		GetTrip(ctx context.Context, id uuid.UUID) (trip.Trip, error)
	}
)
