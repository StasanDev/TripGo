package position

import (
	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	api "github.com/StasanDev/avitoLabs/internal/generated"
)

func ToAPI(pos trip.TripPosition) api.TripPosition {
	return api.TripPosition{
		Id:     pos.ID,
		TripId: pos.TripID,
		Coordinates: api.Coordinates{
			Latitude:  pos.Coordinates.Latitude,
			Longitude: pos.Coordinates.Longitude,
		},
		RecordedAt: pos.RecordedAt,
	}
}
