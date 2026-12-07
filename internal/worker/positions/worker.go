package positions

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (p *Pool) runWorker(ctx context.Context) {
	for ctx.Err() == nil {
		item := p.queue.pop()
		if item == nil {
			return
		}
		if ctx.Err() != nil {
			p.queue.done(item)
			return
		}

		p.requestPosition(ctx, item)
	}
}

func (p *Pool) requestPosition(ctx context.Context, item *task) {
	defer p.queue.done(item)
	ctx, span := p.tracer.Start(ctx, "positions.request",
		trace.WithNewRoot(), trace.WithLinks(trace.Link{SpanContext: item.scanSpan}),
	)
	defer span.End()

	p.activeWorkers.Add(1)
	defer p.activeWorkers.Add(-1)
	started := time.Now()

	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}

		err := fmt.Errorf("request position panicked: %v", recovered)
		p.metrics.RecordPositionRequest(ctx, time.Since(started), err)
		span.RecordError(err)
		span.SetStatus(codes.Error, "request position panicked")
		p.logger.ErrorContext(
			ctx,
			"panic recovered",
			slog.Any("panic", recovered),
			slog.Any("trip_id", item.TripID),
			slog.String("stack", string(debug.Stack())),
		)
	}()

	err := p.service.RequestPosition(ctx, item.TripID, item.DriverID)
	p.metrics.RecordPositionRequest(ctx, time.Since(started), err)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "request position failed")
		if ctx.Err() == nil {
			p.logger.WarnContext(ctx, "request position failed", "trip_id", item.TripID, "error", err)
		}
	}
}
