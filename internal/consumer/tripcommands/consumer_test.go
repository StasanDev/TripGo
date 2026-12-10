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

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

const (
	commandsTopic = "trip.commands.v1"
	dlqTopic      = "trip.commands.v1.dlq"
)

type commandStore struct {
	processed map[uuid.UUID]uuid.UUID
	created   []trip.Trip
	recorded  []uuid.UUID
}

func (s *commandStore) LockAndFindTrip(_ context.Context, id uuid.UUID) (uuid.UUID, bool, error) {
	tripID, found := s.processed[id]
	return tripID, found, nil
}

func (s *commandStore) Reserve(_ context.Context, commandID, tripID uuid.UUID) error {
	s.processed[commandID] = tripID
	return nil
}

func (s *commandStore) CreateTrip(_ context.Context, input trip.TripInput) (trip.Trip, bool, error) {
	created, err := trip.NewTrip(input, uuid.New(), time.Now().UTC())
	if err != nil {
		return trip.Trip{}, false, err
	}
	s.created = append(s.created, created)
	return created, false, nil
}

func (s *commandStore) Create(_ context.Context, id uuid.UUID) {
	s.recorded = append(s.recorded, id)
}

type txStub struct{}

func (txStub) Do(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type kafkaStub struct {
	published []*kgo.Record
	committed []*kgo.Record
	calls     []string
}

func (*kafkaStub) Poll(context.Context, int) kgo.Fetches {
	panic("unexpected poll")
}

func (s *kafkaStub) Commit(_ context.Context, records ...*kgo.Record) error {
	s.committed = append(s.committed, records...)
	s.calls = append(s.calls, "commit")
	return nil
}

func (*kafkaStub) Rewind(map[string]map[int32]kgo.EpochOffset) {
	panic("unexpected rewind")
}

func (*kafkaStub) AllowRebalance() {}

func (*kafkaStub) ProcessSpan(record *kgo.Record) (context.Context, trace.Span) {
	return record.Context, trace.SpanFromContext(record.Context)
}

func (s *kafkaStub) Produce(_ context.Context, record *kgo.Record) error {
	s.published = append(s.published, record)
	s.calls = append(s.calls, "publish")
	return nil
}

type consumeMetricsStub struct{}

func (consumeMetricsStub) AddCommandConsumed(context.Context, string) {}

func (consumeMetricsStub) RecordConsumeDuration(context.Context, string, time.Duration) {}

func commandPayload(t *testing.T, commandID, driverID uuid.UUID) []byte {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"command_id": commandID, "user_id": uuid.New(), "driver_id": driverID,
		"start_point": map[string]float64{"latitude": 59.9, "longitude": 30.3},
		"end_point":   map[string]float64{"latitude": 59.8, "longitude": 30.4},
		"price":       1450,
		"issued_at":   time.Date(2026, time.August, 24, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	return payload
}

func TestHandleCreatesTripOnceForRepeatedCommand(t *testing.T) {
	store := &commandStore{processed: make(map[uuid.UUID]uuid.UUID)}
	handler := NewHandler(store, txStub{}, store, store)
	commandID, driverID := uuid.New(), uuid.New()
	payload := commandPayload(t, commandID, driverID)

	first, err := handler.Handle(t.Context(), payload)
	require.NoError(t, err)
	assert.False(t, first.Duplicate)
	require.Len(t, store.created, 1)
	assert.Equal(t, driverID, store.created[0].DriverID)
	assert.Equal(t, store.created[0].ID, first.TripID)
	assert.Equal(t, first.TripID, store.processed[commandID])

	again, err := handler.Handle(t.Context(), payload)
	require.NoError(t, err)
	assert.Equal(t, Result{TripID: first.TripID, Duplicate: true}, again)
	assert.Len(t, store.created, 1)
	assert.Equal(t, []uuid.UUID{first.TripID}, store.recorded)
}

func TestConsumerSendsMalformedCommandToDLQAndContinuesPartition(t *testing.T) {
	store := &commandStore{processed: make(map[uuid.UUID]uuid.UUID)}
	client := &kafkaStub{}
	consumer := NewConsumer(client, NewHandler(store, txStub{}, store, store),
		dlqTopic, slog.New(slog.DiscardHandler), consumeMetricsStub{})
	commandID, driverID := uuid.New(), uuid.New()
	malformed := &kgo.Record{
		Topic: commandsTopic, Key: []byte(driverID.String()), Value: []byte(`{"command_id":`),
		Partition: 2, Offset: 41, Context: t.Context(),
		Headers: []kgo.RecordHeader{{Key: "content-type", Value: []byte("application/json")}},
	}
	next := &kgo.Record{
		Topic: commandsTopic, Key: malformed.Key, Value: commandPayload(t, commandID, driverID),
		Partition: malformed.Partition, Offset: 42, Context: t.Context(),
	}
	fetches := kgo.Fetches{{Topics: []kgo.FetchTopic{{Topic: commandsTopic, Partitions: []kgo.FetchPartition{
		{Partition: malformed.Partition, Records: []*kgo.Record{malformed, next}},
	}}}}}

	require.False(t, consumer.handleBatch(t.Context(), t.Context(), fetches))
	require.Len(t, client.published, 1)
	deadLetter := client.published[0]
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

	require.Len(t, store.created, 1)
	assert.Equal(t, store.created[0].ID, store.processed[commandID])
	assert.Equal(t, []*kgo.Record{next}, client.committed)
	assert.Equal(t, []string{"publish", "commit"}, client.calls)
}
