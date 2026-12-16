package create

import (
	"context"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

type creator interface {
	Create(ctx context.Context, tripID uuid.UUID, input trip.TripPositionInput) (trip.TripPosition, error)
}
