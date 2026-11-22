package create

import (
	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	api "github.com/StasanDev/avitoLabs/internal/generated"
)

func positionInputFromAPI(body api.PositionData) trip.TripPositionInput {
	return trip.TripPositionInput{
		Coordinates: trip.Coordinates{
			Latitude:  body.Coordinates.Latitude,
			Longitude: body.Coordinates.Longitude,
		},
		RecordedAt: body.RecordedAt,
	}
}
