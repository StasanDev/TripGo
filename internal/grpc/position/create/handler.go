package create

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/domainerror"
	"github.com/StasanDev/avitoLabs/internal/grpc/position"
	grpctrip "github.com/StasanDev/avitoLabs/internal/grpc/trip"
)

type creator interface {
	Create(ctx context.Context, tripID uuid.UUID, input trip.TripPositionInput) (trip.TripPosition, error)
}

type Handler struct {
	creator creator
	logger  *slog.Logger
}

func NewHandler(creator creator, logger *slog.Logger) *Handler {
	return &Handler{creator: creator, logger: logger}
}

func (h *Handler) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	tripID, err := uuid.Parse(req.GetTripId())
	if err != nil {
		return nil, domainerror.InvalidRequest("invalid trip id")
	}
	coordinates, err := grpctrip.CoordinatesFromProto("coordinates", req.GetCoordinates())
	if err != nil {
		return nil, err
	}
	recordedAt := req.GetRecordedAt()
	if recordedAt == nil {
		return nil, domainerror.InvalidRequest("recorded_at is required")
	}
	if err := recordedAt.CheckValid(); err != nil {
		return nil, domainerror.InvalidRequest("invalid recorded_at")
	}

	pos, err := h.creator.Create(ctx, tripID, trip.TripPositionInput{
		Coordinates: coordinates,
		RecordedAt:  recordedAt.AsTime(),
	})
	if err != nil {
		rpcErr := domainerror.Problem(err)
		if status.Code(rpcErr) == codes.Internal {
			h.logger.ErrorContext(ctx, "add position failed",
				slog.String("trip_id", tripID.String()), slog.Any("error", err))
		}
		return nil, rpcErr
	}
	return position.ToProto(pos), nil
}
