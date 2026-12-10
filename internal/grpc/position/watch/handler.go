package watch

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/domainerror"
	"github.com/StasanDev/avitoLabs/internal/grpc/position"
	"github.com/StasanDev/avitoLabs/internal/infra/positionstream"
)

type tripGetter interface {
	GetTrip(ctx context.Context, id uuid.UUID) (trip.Trip, error)
}

type Handler struct {
	trips  tripGetter
	hub    *positionstream.Hub
	logger *slog.Logger
}

func NewHandler(trips tripGetter, hub *positionstream.Hub, logger *slog.Logger) *Handler {
	return &Handler{trips: trips, hub: hub, logger: logger}
}

func (h *Handler) WatchTripPositions(req *tripv1.WatchTripPositionsRequest, stream tripv1.TripService_WatchTripPositionsServer) error {
	tripID, err := uuid.Parse(req.GetTripId())
	if err != nil {
		return domainerror.InvalidRequest("invalid trip id")
	}

	ctx := stream.Context()
	updates, subscription, unsubscribe := h.hub.Subscribe(ctx, tripID)
	defer unsubscribe()

	storedTrip, err := h.trips.GetTrip(subscription, tripID)
	if subscription.Err() != nil {
		return endStatus(ctx, subscription)
	}
	if err != nil {
		rpcErr := domainerror.Problem(err)
		if status.Code(rpcErr) == codes.Internal {
			h.logger.ErrorContext(ctx, "watch trip positions failed", slog.String("trip_id", tripID.String()), slog.Any("error", err))
		}
		return rpcErr
	}
	if storedTrip.Status == trip.TripStatusCompleted {
		return domainerror.Problem(trip.ErrTripCompleted)
	}
	if err := stream.SendHeader(nil); err != nil {
		return err
	}

	written := make(chan error, 1)
	go func() { written <- sendPositions(subscription, stream, updates) }()
	select {
	case <-subscription.Done():
		return endStatus(ctx, subscription)
	case err := <-written:
		if subscription.Err() != nil {
			return endStatus(ctx, subscription)
		}
		return err
	}
}

func sendPositions(ctx context.Context, stream tripv1.TripService_WatchTripPositionsServer, updates <-chan trip.TripPosition) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case pos := <-updates:
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := stream.Send(position.ToProto(pos)); err != nil {
				return err
			}
		}
	}
}

func endStatus(stream, subscription context.Context) error {
	if err := stream.Err(); err != nil {
		return status.FromContextError(err).Err()
	}
	if errors.Is(context.Cause(subscription), positionstream.ErrSlowSubscriber) {
		return status.Error(codes.ResourceExhausted, positionstream.ErrSlowSubscriber.Error())
	}
	return nil
}
