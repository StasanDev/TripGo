package telemetry

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const positionResultKey = attribute.Key("result")

type PositionMetrics struct {
	meter         metric.Meter
	saved         metric.Int64Counter
	staleChecks   metric.Int64Counter
	staleRowsRead metric.Int64Histogram
	requests      metric.Int64Counter
	duration      metric.Float64Histogram
	queueSize     metric.Int64ObservableGauge
	workersActive metric.Int64ObservableGauge
}

func NewPositionMetrics(provider metric.MeterProvider) (*PositionMetrics, error) {
	m := &PositionMetrics{meter: provider.Meter(instrumentationScope)}
	var err error

	m.saved, err = m.meter.Int64Counter("tripgo.positions.saved", metric.WithUnit("{position}"))
	if err != nil {
		return nil, fmt.Errorf("create positions saved counter: %w", err)
	}
	m.staleChecks, err = m.meter.Int64Counter("tripgo.stale_checks", metric.WithUnit("{trip}"))
	if err != nil {
		return nil, fmt.Errorf("create stale checks counter: %w", err)
	}
	m.staleRowsRead, err = m.meter.Int64Histogram("tripgo.stale_checks.rows_read", metric.WithUnit("{row}"))
	if err != nil {
		return nil, fmt.Errorf("create stale rows read histogram: %w", err)
	}
	m.requests, err = m.meter.Int64Counter("tripgo.position_requests", metric.WithUnit("{request}"))
	if err != nil {
		return nil, fmt.Errorf("create position requests counter: %w", err)
	}
	m.duration, err = m.meter.Float64Histogram(
		"tripgo.position_requests.duration",
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5),
	)
	if err != nil {
		return nil, fmt.Errorf("create position request duration histogram: %w", err)
	}
	m.queueSize, err = m.meter.Int64ObservableGauge("tripgo.position_requests.queue.size", metric.WithUnit("{task}"))
	if err != nil {
		return nil, fmt.Errorf("create position queue size gauge: %w", err)
	}
	m.workersActive, err = m.meter.Int64ObservableGauge(
		"tripgo.position_requests.workers.active", metric.WithUnit("{worker}"),
	)
	if err != nil {
		return nil, fmt.Errorf("create active position workers gauge: %w", err)
	}
	return m, nil
}

func (m *PositionMetrics) ObservePool(queueSize, activeWorkers func() int64) error {
	_, err := m.meter.RegisterCallback(func(_ context.Context, observer metric.Observer) error {
		observer.ObserveInt64(m.queueSize, queueSize())
		observer.ObserveInt64(m.workersActive, activeWorkers())
		return nil
	}, m.queueSize, m.workersActive)
	if err != nil {
		return fmt.Errorf("register position pool metrics: %w", err)
	}
	return nil
}

func (m *PositionMetrics) PositionSaved(ctx context.Context) {
	m.saved.Add(ctx, 1)
}

func (m *PositionMetrics) RecordStaleCheck(ctx context.Context, result string) {
	m.staleChecks.Add(ctx, 1, metric.WithAttributes(positionResultKey.String(result)))
}

func (m *PositionMetrics) RecordStaleRowsRead(ctx context.Context, rows int64) {
	m.staleRowsRead.Record(ctx, rows)
}

func (m *PositionMetrics) RecordPositionRequest(ctx context.Context, duration time.Duration, err error) {
	result := "success"
	if err != nil {
		result = "error"
	}
	attrs := metric.WithAttributes(positionResultKey.String(result))
	m.requests.Add(ctx, 1, attrs)
	m.duration.Record(ctx, duration.Seconds(), attrs)
}

func (m *PositionMetrics) PositionRequestCancelled(ctx context.Context) {
	m.requests.Add(ctx, 1, metric.WithAttributes(positionResultKey.String("cancelled")))
}
