package tripcommands

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

func (c *Consumer) sendToDLQ(ctx context.Context, record *kgo.Record, processingErr error) bool {
	dlqRecord := &kgo.Record{
		Topic: c.broker.TripCommandsDLQTopic,
		Key:   record.Key,
		Value: record.Value,
		Headers: append(append([]kgo.RecordHeader(nil), record.Headers...),
			kgo.RecordHeader{Key: "dlq.reason", Value: []byte("processing_error")},
			kgo.RecordHeader{Key: "dlq.error", Value: dlqError(processingErr)},
			kgo.RecordHeader{Key: "dlq.original_topic", Value: []byte(record.Topic)},
			kgo.RecordHeader{Key: "dlq.original_partition", Value: strconv.AppendInt(nil, int64(record.Partition), 10)},
			kgo.RecordHeader{Key: "dlq.original_offset", Value: strconv.AppendInt(nil, record.Offset, 10)},
			kgo.RecordHeader{Key: "dlq.occurred_at", Value: time.Now().UTC().AppendFormat(nil, time.RFC3339Nano)},
		),
	}
	publishCtx, cancel := context.WithTimeout(ctx, c.broker.RequestTimeout)
	defer cancel()
	err := c.client.Produce(publishCtx, dlqRecord)
	attrs := []slog.Attr{
		slog.String("topic", record.Topic), slog.Int("partition", int(record.Partition)),
		slog.Int64("offset", record.Offset), slog.String("dlq_topic", c.broker.TripCommandsDLQTopic),
		slog.Any("error", processingErr),
	}
	if err != nil {
		c.logger.LogAttrs(ctx, slog.LevelError, "publish trip command to DLQ failed", append(attrs, slog.Any("publish_error", err))...)
		return false
	}
	c.logger.LogAttrs(ctx, slog.LevelError, "trip command sent to DLQ", attrs...)
	return true
}

func dlqError(err error) []byte {
	const maxBytes = 1024
	message := err.Error()
	if len(message) > maxBytes {
		message = message[:maxBytes]
		message = strings.ToValidUTF8(message, "")
	}
	return []byte(message)
}
