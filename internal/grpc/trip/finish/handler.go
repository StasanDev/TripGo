package finish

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
	finisher finisher
	logger   *slog.Logger
}

func NewHandler(finisher finisher, logger *slog.Logger) *Handler {
	return &Handler{
		finisher: finisher,
		logger:   logger,
	}
}

func (h *Handler) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	id, err := uuid.Parse(req.GetTripId())
	if err != nil {
		return nil, domainerror.InvalidRequest("invalid trip id")
	}
	tripOut, err := h.finisher.FinishTrip(ctx, id)
	if err != nil {
		rpcErr := domainerror.Problem(err)
		if status.Code(rpcErr) == codes.Internal {
			h.logger.ErrorContext(
				ctx,
				"finish trip failed",
				slog.String("trip_id", id.String()),
				slog.Any("error", err),
			)
		}
		return nil, rpcErr
	}
	return trip.ToProto(tripOut), nil
}
