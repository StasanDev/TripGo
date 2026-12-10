package trip

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
)

func ToProto(trip trip.Trip) *tripv1.Trip {
	return &tripv1.Trip{
		Id:       trip.ID.String(),
		UserId:   trip.UserID.String(),
		DriverId: trip.DriverID.String(),
		StartPoint: &tripv1.Coordinates{
			Latitude:  trip.StartPoint.Latitude,
			Longitude: trip.StartPoint.Longitude,
		},
		EndPoint: &tripv1.Coordinates{
			Latitude:  trip.EndPoint.Latitude,
			Longitude: trip.EndPoint.Longitude,
		},
		Price:          trip.Price,
		Status:         parseTripStatus(trip.Status),
		StartedAt:      toTimestamp(&trip.StartedAt),
		FinishedAt:     toTimestamp(trip.FinishedAt),
		LastPositionAt: toTimestamp(trip.LastPositionAt),
	}
}

func toTimestamp(at *time.Time) *timestamppb.Timestamp {
	if at == nil || at.IsZero() {
		return nil
	}
	return timestamppb.New(*at)
}

func parseTripStatus(status trip.TripStatus) tripv1.TripStatus {
	switch status {
	case trip.TripStatusActive:
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case trip.TripStatusCompleted:
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}
