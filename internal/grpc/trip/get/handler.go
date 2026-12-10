package get

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/domainerror"
	"github.com/StasanDev/avitoLabs/internal/grpc/trip"
)

type Handler struct {
	getter getter
	logger *slog.Logger
}

func NewHandler(getter getter, logger *slog.Logger) *Handler {
	return &Handler{
		getter: getter,
		logger: logger,
	}
}

func (h *Handler) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	id, err := uuid.Parse(req.GetTripId())
	if err != nil {
		return nil, domainerror.InvalidRequest("invalid trip id")
	}
	tripOut, err := h.getter.GetTrip(ctx, id)
	if err != nil {
		rpcErr := domainerror.Problem(err)
		if status.Code(rpcErr) == codes.Internal {
			h.logger.ErrorContext(
				ctx,
				"get trip failed",
				slog.String("trip_id", id.String()),
				slog.Any("error", err),
			)
		}
		return nil, rpcErr
	}
	return trip.ToProto(tripOut), nil
}
