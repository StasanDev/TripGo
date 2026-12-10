package create

import (
	"math"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/domainerror"
)

func tripInputFromProto(req *tripv1.CreateTripRequest) (trip.TripInput, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return trip.TripInput{}, domainerror.InvalidRequest("invalid user id")
	}
	driverID, err := uuid.Parse(req.GetDriverId())
	if err != nil {
		return trip.TripInput{}, domainerror.InvalidRequest("invalid driver id")
	}
	startPoint, err := coordsFromProto(req.GetStartPoint())
	if err != nil {
		return trip.TripInput{}, err
	}
	endPoint, err := coordsFromProto(req.GetEndPoint())
	if err != nil {
		return trip.TripInput{}, err
	}
	return trip.TripInput{
		UserID:   userID,
		DriverID: driverID,
		StartPoint: trip.Coordinates{
			Latitude:  startPoint.Latitude,
			Longitude: startPoint.Longitude,
		},
		EndPoint: trip.Coordinates{
			Latitude:  endPoint.Latitude,
			Longitude: endPoint.Longitude,
		},
		Price: req.GetPrice(),
	}, nil
}

func coordsFromProto(value *tripv1.Coordinates) (trip.Coordinates, error) {
	if value == nil || math.IsNaN(value.Latitude) || math.IsNaN(value.Longitude) {
		return trip.Coordinates{}, domainerror.InvalidRequest("coordinates are required and must be finite")
	}
	return trip.Coordinates{Latitude: value.Latitude, Longitude: value.Longitude}, nil
}
