package telemetry

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var bucketBoundaries = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10}

type MessagingMetrics struct {
	meter           metric.Meter
	published       metric.Int64Counter
	publishDuration metric.Float64Histogram
	consumed        metric.Int64Counter
	consumeDuration metric.Float64Histogram
	consumerLag     metric.Int64ObservableGauge
}

func NewMessagingMetrics(provider metric.MeterProvider) (*MessagingMetrics, error) {
	meter := provider.Meter(instrumentationScope)
	published, err := meter.Int64Counter("tripgo.events.published", metric.WithUnit("{event}"))
	if err != nil {
		return nil, fmt.Errorf("create events published counter: %w", err)
	}
	publishDuration, err := meter.Float64Histogram(
		"messaging.publish.duration",
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(bucketBoundaries...),
	)
	if err != nil {
		return nil, fmt.Errorf("create event publish duration histogram: %w", err)
	}
	consumed, err := meter.Int64Counter("tripgo.commands.consumed", metric.WithUnit("{command}"))
	if err != nil {
		return nil, fmt.Errorf("create commands consumed counter: %w", err)
	}
	consumeDuration, err := meter.Float64Histogram(
		"messaging.consume.duration",
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(bucketBoundaries...),
	)
	if err != nil {
		return nil, fmt.Errorf("create command consume duration histogram: %w", err)
	}
	consumerLag, err := meter.Int64ObservableGauge("tripgo.consumer.lag", metric.WithUnit("{message}"))
	if err != nil {
		return nil, fmt.Errorf("create consumer lag gauge: %w", err)
	}
	return &MessagingMetrics{
		meter:           meter,
		published:       published,
		publishDuration: publishDuration,
		consumed:        consumed,
		consumeDuration: consumeDuration,
		consumerLag:     consumerLag,
	}, nil
}

func (m *MessagingMetrics) AddEventPublished(ctx context.Context, eventType, result string) {
	m.published.Add(ctx, 1, metric.WithAttributes(
		attribute.String("event_type", eventType),
		attribute.String("result", result),
	))
}

func (m *MessagingMetrics) RecordPublishDuration(ctx context.Context, destination string, duration time.Duration) {
	m.publishDuration.Record(ctx, duration.Seconds(), metric.WithAttributes(
		attribute.String("messaging.destination.name", destination),
	))
}

func (m *MessagingMetrics) AddCommandConsumed(ctx context.Context, result string) {
	m.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (m *MessagingMetrics) RecordConsumeDuration(ctx context.Context, destination string, duration time.Duration) {
	m.consumeDuration.Record(ctx, duration.Seconds(), metric.WithAttributes(
		attribute.String("messaging.destination.name", destination),
	))
}

func (m *MessagingMetrics) ObserveConsumerLag(
	timeout time.Duration,
	readLag func(context.Context) (int64, error),
) (metric.Registration, error) {
	registration, err := m.meter.RegisterCallback(func(ctx context.Context, observer metric.Observer) error {
		queryCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		lag, err := readLag(queryCtx)
		if err == nil {
			observer.ObserveInt64(m.consumerLag, lag)
		}
		return nil
	}, m.consumerLag)
	if err != nil {
		return nil, fmt.Errorf("register consumer lag metric: %w", err)
	}
	return registration, nil
}
