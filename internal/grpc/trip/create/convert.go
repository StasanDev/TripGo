package create

import (
	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/domainerror"
	grpctrip "github.com/StasanDev/avitoLabs/internal/grpc/trip"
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
	startPoint, err := grpctrip.CoordinatesFromProto("start_point", req.GetStartPoint())
	if err != nil {
		return trip.TripInput{}, err
	}
	endPoint, err := grpctrip.CoordinatesFromProto("end_point", req.GetEndPoint())
	if err != nil {
		return trip.TripInput{}, err
	}
	if req.Price == nil {
		return trip.TripInput{}, domainerror.InvalidRequest("price is required")
	}
	return trip.TripInput{
		UserID:     userID,
		DriverID:   driverID,
		StartPoint: startPoint,
		EndPoint:   endPoint,
		Price:      req.GetPrice(),
	}, nil
}
