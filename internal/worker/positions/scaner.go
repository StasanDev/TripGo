package positions

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/codes"
)

func (p *Pool) runScanner(ctx context.Context, ticker <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ticker:
			if !ok {
				return
			}
		}
		if ctx.Err() != nil {
			return
		}
		p.scan(ctx)
	}
}

func (p *Pool) scan(ctx context.Context) {
	ctx, span := p.tracer.Start(ctx, "positions.scan")
	defer span.End()

	trips, err := p.repo.ListStaleTrips(ctx)
	if err != nil {
		if ctx.Err() == nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "list stale trips failed")
			p.logger.WarnContext(ctx, "list stale trips failed", "error", err)
		}
		return
	}

	scanSpan := span.SpanContext()
	for _, t := range trips {
		if ctx.Err() != nil {
			return
		}
		result, evicted := p.queue.tryEnqueue(task{StaleTrip: t, scanSpan: scanSpan})
		p.metrics.RecordStaleCheck(ctx, string(result))
		if result == dropped {
			p.logger.WarnContext(ctx, "position queue full", "trip_id", t.TripID)
		}
		if evicted != nil {
			p.metrics.RecordStaleCheck(ctx, string(dropped))
			p.logger.WarnContext(ctx, "position task evicted", "trip_id", evicted.TripID)
		}
	}
}
