package position

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
)

func ToProto(pos trip.TripPosition) *tripv1.Position {
	return &tripv1.Position{
		Id:     pos.ID,
		TripId: pos.TripID.String(),
		Coordinates: &tripv1.Coordinates{
			Latitude:  pos.Coordinates.Latitude,
			Longitude: pos.Coordinates.Longitude,
		},
		RecordedAt: timestamppb.New(pos.RecordedAt),
	}
}
