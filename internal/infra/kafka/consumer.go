package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/plugin/kotel"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/StasanDev/avitoLabs/internal/config"
)

type Consumer struct {
	client         *kgo.Client
	admin          *kadm.Client
	tracer         *kotel.Tracer
	commandsTopic  string
	consumerGroup  string
	requestTimeout time.Duration
}

type fetchTracer struct {
	tracer *kotel.Tracer
}

func (t fetchTracer) OnFetchRecordBuffered(record *kgo.Record) {
	t.tracer.OnFetchRecordBuffered(record)
}

func (t fetchTracer) OnFetchRecordUnbuffered(record *kgo.Record, polled bool) {
	t.tracer.OnFetchRecordUnbuffered(record, polled)
}

func NewConsumerClient(
	cfg config.BrokerConfig,
	meterProvider metric.MeterProvider,
	tracerProvider trace.TracerProvider,
) (*Consumer, error) {
	kafkaTracer := kotel.NewTracer(
		kotel.TracerPropagator(otel.GetTextMapPropagator()),
		kotel.TracerProvider(tracerProvider),
		kotel.ConsumerGroup(cfg.ConsumerGroup),
	)
	kafkaMeter := kotel.NewMeter(
		kotel.MeterProvider(meterProvider),
	)

	client, err := kgo.NewClient(
		kgo.SeedBrokers(cfg.Addresses()...),
		kgo.WithHooks(fetchTracer{tracer: kafkaTracer}, kafkaMeter),
		kgo.ConsumerGroup(cfg.ConsumerGroup),
		kgo.ConsumeTopics(cfg.TripCommandsTopic),
		kgo.DisableAutoCommit(),
		kgo.ProducerBatchMaxBytes(cfg.DLQMaxBytes),
		kgo.BlockRebalanceOnPoll(),
		kgo.RecordDeliveryTimeout(cfg.RequestTimeout),
		kgo.AllowIdempotentProduceCancellation(),
	)
	if err != nil {
		return nil, fmt.Errorf("create Kafka consumer: %w", err)
	}

	return &Consumer{
		client:         client,
		admin:          kadm.NewClient(client),
		tracer:         kafkaTracer,
		commandsTopic:  cfg.TripCommandsTopic,
		consumerGroup:  cfg.ConsumerGroup,
		requestTimeout: cfg.RequestTimeout,
	}, nil
}

func (c *Consumer) Poll(ctx context.Context, limit int) kgo.Fetches {
	return c.client.PollRecords(ctx, limit)
}

func (c *Consumer) Commit(ctx context.Context, records ...*kgo.Record) error {
	return c.client.CommitRecords(ctx, records...)
}

func (c *Consumer) Rewind(offsets map[string]map[int32]kgo.EpochOffset) {
	c.client.SetOffsets(offsets)
}

func (c *Consumer) Produce(ctx context.Context, record *kgo.Record) error {
	return c.client.ProduceSync(ctx, record).FirstErr()
}

func (c *Consumer) AllowRebalance() {
	c.client.AllowRebalance()
}

func (c *Consumer) ProcessSpan(record *kgo.Record) (context.Context, trace.Span) {
	return c.tracer.WithProcessSpan(record)
}

func (c *Consumer) ConsumerLag(ctx context.Context) (int64, error) {
	lags, err := c.admin.Lag(ctx, c.consumerGroup)
	if err != nil {
		return 0, fmt.Errorf("get consumer group lag: %w", err)
	}
	if err := lags.Error(); err != nil {
		return 0, fmt.Errorf("get consumer group lag: %w", err)
	}

	groupLag, ok := lags[c.consumerGroup]
	partitions := groupLag.Lag[c.commandsTopic]
	if !ok || len(partitions) == 0 {
		return 0, fmt.Errorf("consumer group %s has no lag data for %s", c.consumerGroup, c.commandsTopic)
	}
	var total int64
	for _, partition := range partitions {
		if partition.Err != nil {
			return 0, fmt.Errorf("get lag for partition %d: %w", partition.Partition, partition.Err)
		}
		total += partition.Lag
	}
	return total, nil
}

func (c *Consumer) Close(ctx context.Context) {
	c.client.AllowRebalance()
	leaveCtx, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()
	_ = c.client.LeaveGroupContext(leaveCtx)
	c.client.CloseAllowingRebalance()
}
