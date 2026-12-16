package tripcommands

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"

	"github.com/StasanDev/avitoLabs/internal/config"
	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

const (
	commandsTopic = "trip.commands.v1"
	dlqTopic      = "trip.commands.v1.dlq"
)

func expectCreate(ctrl *gomock.Controller, commandID, userID, driverID, tripID uuid.UUID, repeated bool) *Handler {
	commands := NewMockcommandRepository(ctrl)
	tx := NewMocktxManager(ctrl)
	trips := NewMocktripCreator(ctrl)
	recorder := NewMocktripRecorder(ctrl)

	count := 1
	if repeated {
		count++
	}
	tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
		return fn(ctx)
	}).Times(count)
	input := trip.TripInput{
		UserID: userID, DriverID: driverID, Price: 1450,
		StartPoint: trip.Coordinates{Latitude: 59.9, Longitude: 30.3},
		EndPoint:   trip.Coordinates{Latitude: 59.8, Longitude: 30.4},
	}
	recorded := recorder.EXPECT().Create(gomock.Any(), tripID)
	gomock.InOrder(
		commands.EXPECT().LockAndFindTrip(gomock.Any(), commandID).Return(uuid.Nil, false, nil),
		trips.EXPECT().CreateTrip(gomock.Any(), input).Return(trip.Trip{ID: tripID}, false, nil),
		commands.EXPECT().Reserve(gomock.Any(), commandID, tripID).Return(nil),
		recorded,
	)
	if repeated {
		commands.EXPECT().LockAndFindTrip(gomock.Any(), commandID).After(recorded).Return(tripID, true, nil)
	}
	return NewHandler(commands, tx, trips, recorder)
}

func commandPayload(t *testing.T, commandID, userID, driverID uuid.UUID) []byte {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"command_id": commandID, "user_id": userID, "driver_id": driverID,
		"start_point": map[string]float64{"latitude": 59.9, "longitude": 30.3},
		"end_point":   map[string]float64{"latitude": 59.8, "longitude": 30.4},
		"price":       1450,
		"issued_at":   time.Date(2026, time.August, 24, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	return payload
}

func jsonHeaders() []kgo.RecordHeader {
	return []kgo.RecordHeader{{Key: "content-type", Value: []byte("application/json")}}
}

func TestHandleCreatesTripOnceForRepeatedCommand(t *testing.T) {
	commandID, userID, driverID, tripID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	handler := expectCreate(gomock.NewController(t), commandID, userID, driverID, tripID, true)
	payload := commandPayload(t, commandID, userID, driverID)
	first, err := handler.Handle(t.Context(), payload)
	require.NoError(t, err)
	assert.Equal(t, Result{TripID: tripID}, first)
	again, err := handler.Handle(t.Context(), payload)
	require.NoError(t, err)
	assert.Equal(t, Result{TripID: tripID, Duplicate: true}, again)
}

func TestConsumerSendsMalformedCommandToDLQAndContinuesPartition(t *testing.T) {
	ctrl := gomock.NewController(t)
	client := NewMockcommandConsumer(ctrl)
	metrics := NewMockconsumerMetrics(ctrl)
	commandID, userID, driverID := uuid.New(), uuid.New(), uuid.New()
	handler := expectCreate(ctrl, commandID, userID, driverID, uuid.New(), false)
	cfg := config.BrokerConfig{TripCommandsDLQTopic: dlqTopic, BatchTimeout: time.Minute, RequestTimeout: time.Second}
	consumer := NewConsumer(client, handler, cfg, slog.New(slog.DiscardHandler), metrics)
	malformed := &kgo.Record{
		Topic: commandsTopic, Key: []byte(driverID.String()), Value: []byte(`{"command_id":`),
		Partition: 2, Offset: 41, Context: t.Context(),
		Headers: jsonHeaders(),
	}
	next := &kgo.Record{
		Topic: commandsTopic, Key: malformed.Key, Value: commandPayload(t, commandID, userID, driverID),
		Partition: malformed.Partition, Offset: 42, Context: t.Context(),
	}
	var deadLetter *kgo.Record
	gomock.InOrder(
		client.EXPECT().ProcessSpan(malformed).Return(t.Context(), trace.SpanFromContext(t.Context())),
		client.EXPECT().Produce(gomock.Any(), gomock.Any()).Do(func(_ context.Context, r *kgo.Record) { deadLetter = r }).Return(nil),
		metrics.EXPECT().AddCommandConsumed(gomock.Any(), "dlq"),
		metrics.EXPECT().RecordConsumeDuration(gomock.Any(), commandsTopic, gomock.Any()),
		client.EXPECT().ProcessSpan(next).Return(t.Context(), trace.SpanFromContext(t.Context())),
		metrics.EXPECT().AddCommandConsumed(gomock.Any(), "ok"),
		metrics.EXPECT().RecordConsumeDuration(gomock.Any(), commandsTopic, gomock.Any()),
		client.EXPECT().Commit(gomock.Any(), next).Return(nil),
		client.EXPECT().AllowRebalance(),
	)
	require.False(t, consumer.handleBatch(t.Context(), t.Context(), batch(malformed, next)))
	require.NotNil(t, deadLetter)
	assert.Equal(t, dlqTopic, deadLetter.Topic)
	assert.Equal(t, malformed.Key, deadLetter.Key)
	assert.Equal(t, malformed.Value, deadLetter.Value)
	require.Len(t, deadLetter.Headers, 7)
	headers := make(map[string]string, len(deadLetter.Headers))
	for _, header := range deadLetter.Headers {
		headers[header.Key] = string(header.Value)
	}
	assert.Equal(t, "application/json", headers["content-type"])
	assert.Equal(t, "processing_error", headers["dlq.reason"])
	assert.Contains(t, headers["dlq.error"], "decode CreateTripCommand")
	assert.Equal(t, commandsTopic, headers["dlq.original_topic"])
	assert.Equal(t, "2", headers["dlq.original_partition"])
	assert.Equal(t, "41", headers["dlq.original_offset"])
	_, err := time.Parse(time.RFC3339Nano, headers["dlq.occurred_at"])
	require.NoError(t, err)
}

func batch(records ...*kgo.Record) kgo.Fetches {
	return kgo.Fetches{{Topics: []kgo.FetchTopic{{Topic: commandsTopic, Partitions: []kgo.FetchPartition{
		{Partition: records[0].Partition, Records: records},
	}}}}}
}
