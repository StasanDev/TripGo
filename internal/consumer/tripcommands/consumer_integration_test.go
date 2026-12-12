//go:build integration

package tripcommands

import (
	"bytes"
	"context"
	"crypto/rand"
	"log/slog"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/mock/gomock"

	"github.com/StasanDev/avitoLabs/internal/config"
	"github.com/StasanDev/avitoLabs/internal/infra/kafka"
	"github.com/StasanDev/avitoLabs/internal/infra/telemetry"
	"github.com/StasanDev/avitoLabs/internal/repository/postgres/command"
	triprepo "github.com/StasanDev/avitoLabs/internal/repository/postgres/trip"
	testkit "github.com/StasanDev/avitoLabs/internal/testkit/postgres"
	"github.com/StasanDev/avitoLabs/internal/usecase/trip/create"
)

func TestKafkaCommandCreatesTripInPostgres(t *testing.T) {
	brokerAddresses := os.Getenv("BROKER_BROKERS")
	if brokerAddresses == "" {
		t.Skip("BROKER_BROKERS is required; use the broker from tripgoctl environment start")
	}
	brokers := config.BrokerConfig{BrokerBrokers: brokerAddresses}.Addresses()
	infra := testkit.Start(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	suffix := uuid.NewString()
	topic, group := "tripgo-integration-"+suffix, "tripgo-integration-group-"+suffix
	producer, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ProducerBatchMaxBytes(1<<20), kgo.ProducerBatchCompression(kgo.NoCompression()))
	require.NoError(t, err)
	t.Cleanup(producer.Close)
	admin := kadm.NewClient(producer)
	inputLimit := strconv.Itoa(1 << 20)
	_, err = admin.CreateTopic(ctx, 1, 1, map[string]*string{"max.message.bytes": &inputLimit}, topic)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := admin.DeleteGroup(cleanupCtx, group)
		assert.NoError(t, err)
		_, err = admin.DeleteTopic(cleanupCtx, topic)
		assert.NoError(t, err)
	})

	const dlqMaxBytes = 2 << 20
	dlq := topic + ".dlq"
	limit := strconv.Itoa(dlqMaxBytes)
	_, err = admin.CreateTopic(ctx, 1, 1, map[string]*string{"max.message.bytes": &limit}, dlq)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := admin.DeleteTopic(cleanupCtx, dlq)
		assert.NoError(t, err)
	})

	const timeout = 3 * time.Second
	tripRepository := triprepo.NewTripRepository(infra.Pool, timeout, time.Minute)
	createTrip := create.NewService(tripRepository, infra.TxManager,
		triprepo.NewIdempotencyRepository(infra.Pool, timeout),
		triprepo.NewTripStatusRepository(infra.Pool, timeout), time.Hour, nil)
	recorder := NewMocktripRecorder(gomock.NewController(t))
	recorder.EXPECT().Create(gomock.Any(), gomock.Any())
	handler := NewHandler(command.NewRepository(timeout), infra.TxManager, createTrip, recorder)
	meterProvider := metricnoop.NewMeterProvider()
	metrics, err := telemetry.NewMessagingMetrics(meterProvider)
	require.NoError(t, err)
	cfg := config.BrokerConfig{
		BrokerBrokers: brokerAddresses, ConsumerGroup: group, TripCommandsTopic: topic, TripCommandsDLQTopic: dlq,
		DLQMaxBytes: dlqMaxBytes, RequestTimeout: timeout, BatchTimeout: 30 * time.Second, RecoveryDelay: time.Second,
	}
	client, err := kafka.NewConsumerClient(cfg, meterProvider, tracenoop.NewTracerProvider())
	require.NoError(t, err)
	consumer := NewConsumer(client, handler, cfg, slog.New(slog.DiscardHandler), metrics)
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
	// Входная запись помещается в 1 МиБ, а с заголовками DLQ уже превышает этот лимит.
	invalid := make([]byte, (1<<20)-200)
	_, err = rand.Read(invalid)
	require.NoError(t, err)
	invalid[0] = '?'
	malformed := &kgo.Record{
		Topic: topic, Key: []byte(driverID.String()), Value: invalid,
		Headers: jsonHeaders(),
	}
	require.NoError(t, producer.ProduceSync(ctx, malformed).FirstErr())
	body := commandPayload(t, commandID, userID, driverID)
	require.NoError(t, producer.ProduceSync(ctx, &kgo.Record{
		Topic: topic, Key: []byte(driverID.String()), Value: body,
		Headers: jsonHeaders(),
	}).FirstErr())

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		offsets, err := admin.FetchOffsets(ctx, group)
		if !assert.NoError(c, err) {
			return
		}
		committed, found := offsets.Lookup(topic, 0)
		if assert.True(c, found, "consumer has not committed the command") {
			assert.Equal(c, int64(2), committed.At)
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

	reader, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ConsumeTopics(dlq), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	require.NoError(t, err)
	defer reader.Close()
	fetched := reader.PollRecords(ctx, 1)
	require.NoError(t, fetched.Err())
	records := fetched.Records()
	require.Len(t, records, 1)
	got := records[0]
	require.True(t, bytes.Equal(malformed.Value, got.Value), "DLQ payload differs")
	assert.Equal(t, malformed.Key, got.Key)
	require.Len(t, got.Headers, len(malformed.Headers)+6)
	assert.Equal(t, malformed.Headers, got.Headers[:len(malformed.Headers)])
	assert.Contains(t, got.Headers, kgo.RecordHeader{Key: "dlq.original_offset", Value: []byte("0")})
}
