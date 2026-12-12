package tripevents_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.uber.org/mock/gomock"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripevents "github.com/StasanDev/avitoLabs/internal/producer/events/trip"
)

func TestPublisherBuildsTripCompletedRecord(t *testing.T) {
	startedAt := time.Date(2026, time.August, 24, 12, 0, 0, 0, time.FixedZone("MSK", 3*60*60))
	finishedAt := startedAt.Add(18 * time.Minute)
	completed := trip.Trip{
		ID: uuid.New(), Status: trip.TripStatusCompleted, StartedAt: startedAt, FinishedAt: &finishedAt,
		TripInput: trip.TripInput{UserID: uuid.New(), DriverID: uuid.New(), Price: 1450},
	}
	ctrl := gomock.NewController(t)
	producer := NewMockproducer(ctrl)
	metrics := NewMockmessagingMetrics(ctrl)
	var record *kgo.Record
	producer.EXPECT().Produce(gomock.Any(), gomock.Any()).Do(func(_ context.Context, r *kgo.Record) {
		record = r
	}).Return(nil)
	metrics.EXPECT().AddEventPublished(gomock.Any(), "trip.completed", "ok")
	publisher := tripevents.NewPublisher(producer, "trip.events.v1", metrics)

	require.NoError(t, publisher.PublishTripCompleted(t.Context(), completed))
	require.NotNil(t, record)
	assert.Equal(t, "trip.events.v1", record.Topic)
	assert.Equal(t, completed.ID.String(), string(record.Key))

	var body map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(record.Value, &body))
	var eventID uuid.UUID
	var occurredAt time.Time
	require.NoError(t, json.Unmarshal(body["event_id"], &eventID))
	require.NotEqual(t, uuid.Nil, eventID)
	require.NoError(t, json.Unmarshal(body["occurred_at"], &occurredAt))
	require.False(t, occurredAt.IsZero())
	expectedBody, err := json.Marshal(map[string]any{
		"event_id": eventID, "event_type": "trip.completed", "trip_id": completed.ID,
		"user_id": completed.UserID, "driver_id": completed.DriverID, "price": int64(1450),
		"started_at": startedAt.UTC(), "finished_at": finishedAt.UTC(), "occurred_at": occurredAt.UTC(),
	})
	require.NoError(t, err)
	assert.JSONEq(t, string(expectedBody), string(record.Value))
	assert.ElementsMatch(t, []kgo.RecordHeader{
		{Key: "event_type", Value: []byte("trip.completed")},
		{Key: "event_id", Value: []byte(eventID.String())},
		{Key: "content-type", Value: []byte("application/json")},
	}, record.Headers)
}
