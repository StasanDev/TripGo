package trip

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/domainerror"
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

func CoordinatesFromProto(field string, value *tripv1.CoordinatesInput) (trip.Coordinates, error) {
	if value == nil {
		return trip.Coordinates{}, domainerror.InvalidRequest(field + " is required")
	}
	if value.Latitude == nil {
		return trip.Coordinates{}, domainerror.InvalidRequest(field + ".latitude is required")
	}
	if value.Longitude == nil {
		return trip.Coordinates{}, domainerror.InvalidRequest(field + ".longitude is required")
	}
	return trip.Coordinates{Latitude: value.GetLatitude(), Longitude: value.GetLongitude()}, nil
}
