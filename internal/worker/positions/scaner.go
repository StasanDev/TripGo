package positions

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/codes"

	"github.com/StasanDev/avitoLabs/internal/model"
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

	var rowsRead int64
	defer func() { p.metrics.RecordStaleRowsRead(ctx, rowsRead) }()

	scanSpan := span.SpanContext()
	var after *model.StaleTripCursor
	for ctx.Err() == nil {
		trips, err := p.repo.ListStaleTrips(ctx, after, p.scanBatchSize)
		if err != nil {
			if ctx.Err() == nil {
				span.RecordError(err)
				span.SetStatus(codes.Error, "list stale trips failed")
				p.logger.WarnContext(ctx, "list stale trips failed", "error", err)
			}
			return
		}
		rowsRead += int64(len(trips))

		for _, t := range trips {
			if ctx.Err() != nil || p.enqueueScannedTrip(ctx, task{StaleTrip: t, scanSpan: scanSpan}) == dropped {
				return
			}
		}
		if len(trips) < p.scanBatchSize {
			return
		}
		last := trips[len(trips)-1]
		after = &model.StaleTripCursor{LastActivityAt: last.LastActivityAt, TripID: last.TripID}
	}
}

func (p *Pool) enqueueScannedTrip(ctx context.Context, item task) enqueueResult {
	result, evicted := p.queue.tryEnqueue(item)
	p.metrics.RecordStaleCheck(ctx, string(result))
	if result == dropped {
		p.logger.WarnContext(ctx, "position queue full", "trip_id", item.TripID)
	}
	if evicted != nil {
		p.metrics.RecordStaleCheck(ctx, string(dropped))
		p.logger.WarnContext(ctx, "position task evicted", "trip_id", evicted.TripID)
	}
	return result
}
