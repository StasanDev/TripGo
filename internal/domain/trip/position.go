package trip

import (
	"time"

	"github.com/google/uuid"
)

type TripPositionInput struct {
	Coordinates Coordinates
	RecordedAt  time.Time
}

type TripPosition struct {
	TripPositionInput
	ID     int64
	TripID uuid.UUID
}

func NewPosition(input TripPositionInput, tripID uuid.UUID) (TripPosition, error) {
	if err := input.Validate(); err != nil {
		return TripPosition{}, err
	}

	return TripPosition{
		TripPositionInput: input,
		TripID:            tripID,
	}, nil
}
