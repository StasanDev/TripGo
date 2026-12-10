package get

import (
	"context"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

type getter interface {
	GetTrip(ctx context.Context, tripID uuid.UUID) (trip.Trip, error)
}
