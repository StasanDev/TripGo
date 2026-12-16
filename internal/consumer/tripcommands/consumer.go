package tripcommands

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace"

	"github.com/StasanDev/avitoLabs/internal/config"
)

const (
	pollBatchSize    = 16
	partitionWorkers = 4
)

type Consumer struct {
	client  commandConsumer
	handler *Handler
	broker  config.BrokerConfig
	logger  *slog.Logger
	metrics consumerMetrics
}

func NewConsumer(
	client commandConsumer,
	handler *Handler,
	broker config.BrokerConfig,
	logger *slog.Logger,
	metrics consumerMetrics,
) *Consumer {
	return &Consumer{
		client:  client,
		handler: handler,
		broker:  broker,
		logger:  logger,
		metrics: metrics,
	}
}

func (c *Consumer) Run(pollCtx, workCtx context.Context) {
	for pollCtx.Err() == nil {
		fetches := c.client.Poll(pollCtx, pollBatchSize)
		if fetches.IsClientClosed() || pollCtx.Err() != nil {
			c.client.AllowRebalance()
			return
		}

		fetchErrors := fetches.Errors()
		for _, failure := range fetchErrors {
			c.logger.WarnContext(
				workCtx,
				"fetch trip commands failed",
				slog.String("topic", failure.Topic),
				slog.Int("partition", int(failure.Partition)),
				slog.Any("error", failure.Err),
			)
		}
		rewound := c.handleBatch(pollCtx, workCtx, fetches)
		if rewound || len(fetchErrors) > 0 {
			timer := time.NewTimer(c.broker.RecoveryDelay)
			select {
			case <-timer.C:
			case <-pollCtx.Done():
			}
			timer.Stop()
		}
	}
}

func (c *Consumer) handleBatch(pollCtx, workCtx context.Context, fetches kgo.Fetches) bool {
	defer c.client.AllowRebalance()
	batchCtx, cancel := context.WithTimeout(workCtx, c.broker.BatchTimeout)
	defer cancel()

	partitions := make(map[int32][]*kgo.Record)
	for record := range fetches.RecordsAll() {
		partitions[record.Partition] = append(partitions[record.Partition], record)
	}
	jobs := make(chan []*kgo.Record, len(partitions))
	for _, records := range partitions {
		jobs <- records
	}
	close(jobs)

	failed := make(chan *kgo.Record, len(partitions))
	var workers sync.WaitGroup
	for range min(len(partitions), partitionWorkers) {
		workers.Go(func() {
			for records := range jobs {
				if first := c.handlePartition(pollCtx, batchCtx, workCtx, records); first != nil {
					failed <- first
				}
			}
		})
	}
	workers.Wait()
	close(failed)

	if pollCtx.Err() != nil || len(failed) == 0 {
		return false
	}
	offsets := make(map[string]map[int32]kgo.EpochOffset)
	for record := range failed {
		if offsets[record.Topic] == nil {
			offsets[record.Topic] = make(map[int32]kgo.EpochOffset)
		}
		offsets[record.Topic][record.Partition] = kgo.EpochOffset{Epoch: record.LeaderEpoch, Offset: record.Offset}
	}
	c.client.Rewind(offsets)
	return true
}

func (c *Consumer) handlePartition(pollCtx, batchCtx, workCtx context.Context, records []*kgo.Record) *kgo.Record {
	processed := 0
	for _, record := range records {
		if pollCtx.Err() != nil || batchCtx.Err() != nil {
			break
		}
		if !c.handleRecord(batchCtx, record) {
			break
		}
		processed++
	}
	if processed > 0 {
		last := records[processed-1]
		commitCtx, cancel := context.WithTimeout(workCtx, c.broker.RequestTimeout)
		err := c.client.Commit(commitCtx, last)
		cancel()
		if err != nil {
			c.logger.ErrorContext(
				workCtx,
				"commit trip commands failed",
				slog.String("topic", last.Topic),
				slog.Int("partition", int(last.Partition)),
				slog.Int64("offset", last.Offset),
				slog.Any("error", err),
			)
			return records[0]
		}
	}
	if processed < len(records) {
		return records[processed]
	}
	return nil
}

func (c *Consumer) handleRecord(ctx context.Context, record *kgo.Record) bool {
	startedAt := time.Now()
	traceCtx, span := c.client.ProcessSpan(record)
	defer span.End()
	ctx = trace.ContextWithSpan(ctx, trace.SpanFromContext(traceCtx))
	defer func() {
		c.metrics.RecordConsumeDuration(ctx, record.Topic, time.Since(startedAt))
	}()
	result, err := c.handler.Handle(ctx, record.Value)
	if err == nil {
		if result.Duplicate {
			c.logger.InfoContext(
				ctx, "duplicate trip command",
				slog.String("trip_id", result.TripID.String()),
				slog.Int("partition", int(record.Partition)),
				slog.Int64("offset", record.Offset))
			c.metrics.AddCommandConsumed(ctx, "duplicate")
		} else {
			c.metrics.AddCommandConsumed(ctx, "ok")
		}
		return true
	}
	span.RecordError(err)
	if ctx.Err() != nil || !c.sendToDLQ(ctx, record, err) {
		return false
	}
	c.metrics.AddCommandConsumed(ctx, "dlq")
	return true
}
