//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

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
		ListStaleTrips(ctx context.Context, after *model.StaleTripCursor, limit int) ([]model.StaleTrip, error)
	}

	pushService interface {
		RequestPosition(ctx context.Context, tripID, driverID uuid.UUID) error
	}

	positionRecorder interface {
		RecordStaleCheck(ctx context.Context, result string)
		RecordStaleRowsRead(ctx context.Context, rows int64)
		RecordPositionRequest(ctx context.Context, duration time.Duration, err error)
	}
)
