package get

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/domainerror"
	"github.com/StasanDev/avitoLabs/internal/grpc/position"
)

type lister interface {
	List(ctx context.Context, tripID uuid.UUID, filter trip.PositionFilter) ([]trip.TripPosition, error)
}

type Handler struct {
	lister lister
	logger *slog.Logger
}

func NewHandler(lister lister, logger *slog.Logger) *Handler {
	return &Handler{lister: lister, logger: logger}
}

func (h *Handler) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	tripID, err := uuid.Parse(req.GetTripId())
	if err != nil {
		return nil, domainerror.InvalidRequest("invalid trip id")
	}
	from, err := timestampBound(req.GetFrom(), "from")
	if err != nil {
		return nil, err
	}
	to, err := timestampBound(req.GetTo(), "to")
	if err != nil {
		return nil, err
	}
	positions, err := h.lister.List(ctx, tripID, trip.PositionFilter{
		From: from, To: to, Limit: int(req.GetLimit()),
	})
	if err != nil {
		rpcErr := domainerror.Problem(err)
		if status.Code(rpcErr) == codes.Internal {
			h.logger.ErrorContext(ctx, "list positions failed",
				slog.String("trip_id", tripID.String()), slog.Any("error", err))
		}
		return nil, rpcErr
	}

	response := &tripv1.ListPositionsResponse{Positions: make([]*tripv1.Position, 0, len(positions))}
	for _, pos := range positions {
		response.Positions = append(response.Positions, position.ToProto(pos))
	}
	return response, nil
}

func timestampBound(value *timestamppb.Timestamp, field string) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	if err := value.CheckValid(); err != nil {
		return nil, domainerror.InvalidRequest("invalid " + field)
	}
	bound := value.AsTime()
	return &bound, nil
}
