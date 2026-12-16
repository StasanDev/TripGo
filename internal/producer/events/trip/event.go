package tripevents

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

const EventTypeTripCompleted = "trip.completed"

type TripCompletedEvent struct {
	EventID    uuid.UUID `json:"event_id"`
	EventType  string    `json:"event_type"`
	TripID     uuid.UUID `json:"trip_id"`
	UserID     uuid.UUID `json:"user_id"`
	DriverID   uuid.UUID `json:"driver_id"`
	Price      int64     `json:"price"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	OccurredAt time.Time `json:"occurred_at"`
}

func NewTripCompletedEvent(trip trip.Trip, eventID uuid.UUID, occurredAt time.Time) (TripCompletedEvent, error) {
	if trip.FinishedAt == nil {
		return TripCompletedEvent{}, errors.New("completed trip has no finished_at")
	}

	return TripCompletedEvent{
		EventID:    eventID,
		EventType:  EventTypeTripCompleted,
		TripID:     trip.ID,
		UserID:     trip.UserID,
		DriverID:   trip.DriverID,
		Price:      trip.Price,
		StartedAt:  trip.StartedAt.UTC(),
		FinishedAt: trip.FinishedAt.UTC(),
		OccurredAt: occurredAt.UTC(),
	}, nil
}
