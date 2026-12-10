package grpc

import (
	"context"

	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	positioncreate "github.com/StasanDev/avitoLabs/internal/grpc/position/create"
	positionget "github.com/StasanDev/avitoLabs/internal/grpc/position/get"
	positionwatch "github.com/StasanDev/avitoLabs/internal/grpc/position/watch"
	"github.com/StasanDev/avitoLabs/internal/grpc/trip/create"
	"github.com/StasanDev/avitoLabs/internal/grpc/trip/finish"
	"github.com/StasanDev/avitoLabs/internal/grpc/trip/get"
)

type Server struct {
	tripv1.UnimplementedTripServiceServer
	createTrip     *create.Handler
	getTrip        *get.Handler
	finishTrip     *finish.Handler
	addPosition    *positioncreate.Handler
	listPositions  *positionget.Handler
	watchPositions *positionwatch.Handler
}

func NewServer(
	createTrip *create.Handler,
	getTrip *get.Handler,
	finishTrip *finish.Handler,
	addPosition *positioncreate.Handler,
	listPositions *positionget.Handler,
	watchPositions *positionwatch.Handler,
) *Server {
	return &Server{
		createTrip:     createTrip,
		getTrip:        getTrip,
		finishTrip:     finishTrip,
		addPosition:    addPosition,
		listPositions:  listPositions,
		watchPositions: watchPositions,
	}
}

func (s *Server) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	return s.createTrip.CreateTrip(ctx, req)
}

func (s *Server) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	return s.getTrip.GetTrip(ctx, req)
}

func (s *Server) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	return s.finishTrip.FinishTrip(ctx, req)
}

func (s *Server) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	return s.addPosition.AddPosition(ctx, req)
}

func (s *Server) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	return s.listPositions.ListPositions(ctx, req)
}

func (s *Server) WatchTripPositions(req *tripv1.WatchTripPositionsRequest, stream tripv1.TripService_WatchTripPositionsServer) error {
	return s.watchPositions.WatchTripPositions(req, stream)
}
