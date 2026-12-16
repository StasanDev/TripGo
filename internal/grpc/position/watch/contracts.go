package watch

import (
	"context"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

type (
	positionSubscriber interface {
		Subscribe(ctx context.Context, tripID uuid.UUID) (<-chan trip.TripPosition, context.Context, func())
	}

	tripGetter interface {
		GetTrip(ctx context.Context, id uuid.UUID) (trip.Trip, error)
	}
)
