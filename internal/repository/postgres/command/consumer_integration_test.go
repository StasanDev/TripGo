//go:build integration

package command_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/StasanDev/avitoLabs/internal/consumer/tripcommands"
	"github.com/StasanDev/avitoLabs/internal/infra/kafka"
	"github.com/StasanDev/avitoLabs/internal/infra/telemetry"
	"github.com/StasanDev/avitoLabs/internal/repository/postgres/command"
	triprepo "github.com/StasanDev/avitoLabs/internal/repository/postgres/trip"
	testkit "github.com/StasanDev/avitoLabs/internal/testkit/postgres"
	"github.com/StasanDev/avitoLabs/internal/usecase/trip/create"
)

type tripRecorderStub struct{}

func (tripRecorderStub) Create(context.Context, uuid.UUID) {}

func TestKafkaCommandCreatesTripInPostgres(t *testing.T) {
	brokerAddresses := os.Getenv("BROKER_BROKERS")
	if brokerAddresses == "" {
		t.Skip("BROKER_BROKERS is required; use the broker from tripgoctl environment start")
	}
	brokers := strings.Split(brokerAddresses, ",")
	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
	}
	infra := testkit.Start(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	suffix := uuid.NewString()
	topic, group := "tripgo-integration-"+suffix, "tripgo-integration-group-"+suffix
	producer, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	require.NoError(t, err)
	t.Cleanup(producer.Close)
	admin := kadm.NewClient(producer)
	_, err = admin.CreateTopic(ctx, 1, 1, nil, topic)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := admin.DeleteGroup(cleanupCtx, group)
		assert.NoError(t, err)
		_, err = admin.DeleteTopic(cleanupCtx, topic)
		assert.NoError(t, err)
	})

	const timeout = 3 * time.Second
	tripRepository := triprepo.NewTripRepository(infra.Pool, timeout, time.Minute)
	createTrip := create.NewService(tripRepository, infra.TxManager,
		triprepo.NewIdempotencyRepository(infra.Pool, timeout),
		triprepo.NewTripStatusRepository(infra.Pool, timeout), time.Hour, nil)
	handler := tripcommands.NewHandler(command.NewRepository(timeout), infra.TxManager, createTrip, tripRecorderStub{})
	meterProvider := metricnoop.NewMeterProvider()
	metrics, err := telemetry.NewMessagingMetrics(meterProvider)
	require.NoError(t, err)
	client, err := kafka.NewConsumerClient(brokers, topic, group, meterProvider, tracenoop.NewTracerProvider())
	require.NoError(t, err)
	consumer := tripcommands.NewConsumer(client, handler, topic+".dlq", slog.New(slog.DiscardHandler), metrics)
	pollCtx, stopPolling := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		consumer.Run(pollCtx, ctx)
	}()
	t.Cleanup(func() {
		stopPolling()
		<-done
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		client.Close(closeCtx)
	})

	commandID, userID, driverID := uuid.New(), uuid.New(), uuid.New()
	body, err := json.Marshal(map[string]any{
		"command_id": commandID, "user_id": userID, "driver_id": driverID,
		"start_point": map[string]float64{"latitude": 59.9, "longitude": 30.3},
		"end_point":   map[string]float64{"latitude": 59.8, "longitude": 30.4},
		"price":       1450,
		"issued_at":   time.Now().UTC(),
	})
	require.NoError(t, err)
	require.NoError(t, producer.ProduceSync(ctx, &kgo.Record{
		Topic: topic, Key: []byte(driverID.String()), Value: body,
		Headers: []kgo.RecordHeader{{Key: "content-type", Value: []byte("application/json")}},
	}).FirstErr())

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		offsets, err := admin.FetchOffsets(ctx, group)
		if !assert.NoError(c, err) {
			return
		}
		committed, found := offsets.Lookup(topic, 0)
		if assert.True(c, found, "consumer has not committed the command") {
			assert.Equal(c, int64(1), committed.At)
		}
	}, 25*time.Second, 250*time.Millisecond)

	var tripID uuid.UUID
	err = infra.Pool.QueryRow(ctx, `SELECT trip_id FROM processed_commands WHERE command_id = $1`, commandID).Scan(&tripID)
	require.NoError(t, err)
	stored, err := tripRepository.GetTrip(ctx, tripID)
	require.NoError(t, err)
	assert.Equal(t, userID, stored.UserID)
	assert.Equal(t, driverID, stored.DriverID)
	assert.Equal(t, int64(1450), stored.Price)
}
