package get

import (
	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	api "github.com/StasanDev/avitoLabs/internal/generated"
	"github.com/StasanDev/avitoLabs/internal/http/position"
)

func listTripPositionToAPI(list []trip.TripPosition) []api.TripPosition {
	positions := make([]api.TripPosition, len(list))
	for i, pos := range list {
		positions[i] = position.ToAPI(pos)
	}
	return positions
}
