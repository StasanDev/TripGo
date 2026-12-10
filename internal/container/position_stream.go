package container

import (
	"context"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/infra/positionstream"
	"github.com/StasanDev/avitoLabs/internal/infra/telemetry"
)

type tripCompletionRecorder struct {
	streams   *positionstream.Hub
	telemetry *telemetry.Providers
}

func (r tripCompletionRecorder) Complete(ctx context.Context, tripID uuid.UUID) {
	r.streams.CloseTrip(tripID)
	r.telemetry.Complete(ctx, tripID)
}
