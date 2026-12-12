//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

package tripcommands

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

type (
	commandRepository interface {
		LockAndFindTrip(ctx context.Context, commandID uuid.UUID) (uuid.UUID, bool, error)
		Reserve(ctx context.Context, commandID, tripID uuid.UUID) error
	}

	txManager interface {
		Do(ctx context.Context, fn func(ctx context.Context) error) error
	}

	tripCreator interface {
		CreateTrip(ctx context.Context, input trip.TripInput) (trip.Trip, bool, error)
	}

	tripRecorder interface {
		Create(ctx context.Context, tripID uuid.UUID)
	}

	commandConsumer interface {
		Poll(ctx context.Context, limit int) kgo.Fetches
		Commit(ctx context.Context, records ...*kgo.Record) error
		Rewind(offsets map[string]map[int32]kgo.EpochOffset)
		AllowRebalance()
		ProcessSpan(record *kgo.Record) (context.Context, trace.Span)
		Produce(ctx context.Context, record *kgo.Record) error
	}

	consumerMetrics interface {
		AddCommandConsumed(ctx context.Context, result string)
		RecordConsumeDuration(ctx context.Context, destination string, duration time.Duration)
	}
)
