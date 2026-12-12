package tripcommands

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

type createTripCommand struct {
	CommandID  uuid.UUID          `json:"command_id"`
	UserID     uuid.UUID          `json:"user_id"`
	DriverID   uuid.UUID          `json:"driver_id"`
	StartPoint commandCoordinates `json:"start_point"`
	EndPoint   commandCoordinates `json:"end_point"`
	Price      *int64             `json:"price"`
	IssuedAt   time.Time          `json:"issued_at"`
}

type commandCoordinates struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

func decodeCommand(payload []byte) (uuid.UUID, trip.TripInput, error) {
	var command createTripCommand
	if err := json.Unmarshal(payload, &command); err != nil {
		return uuid.Nil, trip.TripInput{}, fmt.Errorf("decode CreateTripCommand: %w", err)
	}
	if command.CommandID == uuid.Nil {
		return uuid.Nil, trip.TripInput{}, &trip.ValidationError{Field: "command_id", Reason: "must be a non-empty UUID"}
	}
	if command.IssuedAt.IsZero() {
		return uuid.Nil, trip.TripInput{}, &trip.ValidationError{Field: "issued_at", Reason: "must not be empty"}
	}
	if command.Price == nil {
		return uuid.Nil, trip.TripInput{}, &trip.ValidationError{Field: "price", Reason: "is required"}
	}
	start, err := command.StartPoint.toDomain("start_point")
	if err != nil {
		return uuid.Nil, trip.TripInput{}, err
	}
	end, err := command.EndPoint.toDomain("end_point")
	if err != nil {
		return uuid.Nil, trip.TripInput{}, err
	}
	return command.CommandID, trip.TripInput{
		UserID:     command.UserID,
		DriverID:   command.DriverID,
		StartPoint: start,
		EndPoint:   end,
		Price:      *command.Price,
	}, nil
}

func (c commandCoordinates) toDomain(field string) (trip.Coordinates, error) {
	if c.Latitude == nil || c.Longitude == nil {
		return trip.Coordinates{}, &trip.ValidationError{Field: field, Reason: "latitude and longitude are required"}
	}
	return trip.Coordinates{Latitude: *c.Latitude, Longitude: *c.Longitude}, nil
}
