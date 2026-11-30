package positions

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"

	"github.com/StasanDev/avitoLabs/internal/model"
)

type task struct {
	model.StaleTrip
	scanSpan trace.SpanContext
}

type (
	staleTripLister interface {
		ListStaleTrips(ctx context.Context) ([]model.StaleTrip, error)
	}

	pushService interface {
		RequestPosition(ctx context.Context, tripID, driverID uuid.UUID) error
	}

	positionRecorder interface {
		RecordStaleCheck(ctx context.Context, result string)
		RecordPositionRequest(ctx context.Context, duration time.Duration, err error)
	}
)
