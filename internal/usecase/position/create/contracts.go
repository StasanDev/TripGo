package create

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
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

	pendingRequestCanceller interface {
		Cancel(tripID uuid.UUID) bool
	}

	positionRecorder interface {
		PositionSaved(ctx context.Context)
		PositionRequestCancelled(ctx context.Context)
	}

	positionPublisher interface {
		Publish(pos trip.TripPosition)
	}
)
