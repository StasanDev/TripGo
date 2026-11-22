package create

import (
	"context"
	"time"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	"github.com/google/uuid"
)

type (
	positionRepository interface {
		Create(ctx context.Context, pos trip.TripPosition) (trip.TripPosition, error)
	}

	tripRepository interface {
		UpdateLastPositionAt(ctx context.Context, tripID uuid.UUID, recordedAt time.Time) error
	}
	txManager interface {
		Do(ctx context.Context, fn func(ctx context.Context) error) error
	}
)
