package get

import (
	"context"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

type lister interface {
	List(ctx context.Context, tripID uuid.UUID, filter trip.PositionFilter) ([]trip.TripPosition, error)
}
