package create

import (
	"context"
	"crypto/sha256"
	"log/slog"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/domainerror"
	"github.com/StasanDev/avitoLabs/internal/grpc/trip"
)

type Handler struct {
	creator creator
	logger  *slog.Logger
}

func NewHandler(creator creator, logger *slog.Logger) *Handler {
	return &Handler{
		creator: creator,
		logger:  logger,
	}
}

func (h *Handler) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	input, err := tripInputFromProto(req)
	if err != nil {
		return nil, err
	}
	if keys := metadata.ValueFromIncomingContext(ctx, "idempotency-key"); len(keys) > 0 {
		if len(keys) != 1 {
			return nil, domainerror.InvalidRequest("idempotency-key must have exactly one value")
		}
		key, err := uuid.Parse(keys[0])
		if err != nil {
			return nil, domainerror.InvalidRequest("invalid idempotency-key")
		}
		payload, err := (proto.MarshalOptions{Deterministic: true}).Marshal(req)
		if err != nil {
			h.logger.ErrorContext(
				ctx,
				"marshal create trip request for idempotency",
				slog.Any("error", err),
			)
			return nil, domainerror.Problem(err)
		}
		hash := sha256.Sum256(payload)
		input.IdempotencyKey = &key
		input.RequestHash = hash[:]
	}

	tripOut, _, err := h.creator.CreateTrip(ctx, input)
	if err != nil {
		rpcErr := domainerror.Problem(err)
		if status.Code(rpcErr) == codes.Internal {
			h.logger.ErrorContext(ctx, "create trip failed",
				slog.String("driver_id", input.DriverID.String()),
				slog.Any("error", err),
			)
		}
		return nil, rpcErr
	}
	return trip.ToProto(tripOut), nil
}
