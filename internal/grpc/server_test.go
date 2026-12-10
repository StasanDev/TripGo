package grpc_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	grpctransport "github.com/StasanDev/avitoLabs/internal/grpc"
	positioncreate "github.com/StasanDev/avitoLabs/internal/grpc/position/create"
	positionget "github.com/StasanDev/avitoLabs/internal/grpc/position/get"
	tripcreate "github.com/StasanDev/avitoLabs/internal/grpc/trip/create"
	tripfinish "github.com/StasanDev/avitoLabs/internal/grpc/trip/finish"
	tripget "github.com/StasanDev/avitoLabs/internal/grpc/trip/get"
)

type tripUseCases struct {
	err      error
	trip     trip.Trip
	position trip.TripPosition

	tripInput     trip.TripInput
	positionInput trip.TripPositionInput
	filter        trip.PositionFilter
	tripID        uuid.UUID
	called        bool
}

func (s *tripUseCases) CreateTrip(_ context.Context, input trip.TripInput) (trip.Trip, bool, error) {
	s.tripInput, s.called = input, true
	return s.trip, false, s.err
}

func (s *tripUseCases) GetTrip(_ context.Context, id uuid.UUID) (trip.Trip, error) {
	s.tripID, s.called = id, true
	return s.trip, s.err
}

func (s *tripUseCases) FinishTrip(_ context.Context, id uuid.UUID) (trip.Trip, error) {
	s.tripID, s.called = id, true
	return s.trip, s.err
}

func (s *tripUseCases) Create(_ context.Context, id uuid.UUID, input trip.TripPositionInput) (trip.TripPosition, error) {
	s.tripID, s.positionInput, s.called = id, input, true
	return s.position, s.err
}

func (s *tripUseCases) List(_ context.Context, id uuid.UUID, filter trip.PositionFilter) ([]trip.TripPosition, error) {
	s.tripID, s.filter, s.called = id, filter, true
	return []trip.TripPosition{s.position}, s.err
}

func newTripServer(stub *tripUseCases) *grpctransport.Server {
	logger := slog.New(slog.DiscardHandler)
	return grpctransport.NewServer(tripcreate.NewHandler(stub, logger), tripget.NewHandler(stub, logger),
		tripfinish.NewHandler(stub, logger), positioncreate.NewHandler(stub, logger), positionget.NewHandler(stub, logger), nil)
}

func TestTripServiceMethods(t *testing.T) {
	tripID, userID, driverID := uuid.New(), uuid.New(), uuid.New()
	startedAt := time.Date(2026, time.August, 24, 12, 0, 0, 0, time.UTC)
	recordedAt := startedAt.Add(time.Minute)
	finishedAt := startedAt.Add(2 * time.Minute)
	input := trip.TripInput{
		UserID: userID, DriverID: driverID, Price: 1450,
		StartPoint: trip.Coordinates{Latitude: 59.9, Longitude: 30.3},
		EndPoint:   trip.Coordinates{Latitude: 59.8, Longitude: 30.4},
	}
	positionInput := trip.TripPositionInput{Coordinates: input.StartPoint, RecordedAt: recordedAt}
	active := trip.Trip{TripInput: input, ID: tripID, Status: trip.TripStatusActive, StartedAt: startedAt}
	completed := active
	completed.Status, completed.FinishedAt, completed.LastPositionAt = trip.TripStatusCompleted, &finishedAt, &recordedAt
	storedPosition := trip.TripPosition{TripPositionInput: positionInput, ID: 42, TripID: tripID}
	start := &tripv1.Coordinates{Latitude: 59.9, Longitude: 30.3}
	end := &tripv1.Coordinates{Latitude: 59.8, Longitude: 30.4}
	wantActive := &tripv1.Trip{
		Id: tripID.String(), UserId: userID.String(), DriverId: driverID.String(), Price: 1450,
		StartPoint: start, EndPoint: end, Status: tripv1.TripStatus_TRIP_STATUS_ACTIVE, StartedAt: timestamppb.New(startedAt),
	}
	wantCompleted := proto.CloneOf(wantActive)
	wantCompleted.Status = tripv1.TripStatus_TRIP_STATUS_COMPLETED
	wantCompleted.FinishedAt = timestamppb.New(finishedAt)
	wantCompleted.LastPositionAt = timestamppb.New(recordedAt)
	wantPosition := &tripv1.Position{Id: 42, TripId: tripID.String(), Coordinates: start, RecordedAt: timestamppb.New(recordedAt)}

	methods := []struct {
		name         string
		call         func(context.Context, *grpctransport.Server, string) (proto.Message, error)
		requestID    uuid.UUID
		responseTrip trip.Trip
		want         proto.Message
		check        func(*testing.T, *tripUseCases)
	}{
		{
			name: "CreateTrip",
			call: func(ctx context.Context, s *grpctransport.Server, id string) (proto.Message, error) {
				return s.CreateTrip(ctx, &tripv1.CreateTripRequest{
					UserId: userID.String(), DriverId: id,
					StartPoint: start, EndPoint: end, Price: 1450,
				})
			},
			requestID: driverID, responseTrip: active, want: wantActive,
			check: func(t *testing.T, stub *tripUseCases) {
				t.Helper()
				assert.Equal(t, input, stub.tripInput)
			},
		},
		{
			name: "GetTrip",
			call: func(ctx context.Context, s *grpctransport.Server, id string) (proto.Message, error) {
				return s.GetTrip(ctx, &tripv1.GetTripRequest{TripId: id})
			},
			requestID: tripID, responseTrip: active, want: wantActive,
		},
		{
			name: "FinishTrip",
			call: func(ctx context.Context, s *grpctransport.Server, id string) (proto.Message, error) {
				return s.FinishTrip(ctx, &tripv1.FinishTripRequest{TripId: id})
			},
			requestID: tripID, responseTrip: completed, want: wantCompleted,
		},
		{
			name: "AddPosition",
			call: func(ctx context.Context, s *grpctransport.Server, id string) (proto.Message, error) {
				return s.AddPosition(ctx, &tripv1.AddPositionRequest{TripId: id, Coordinates: start, RecordedAt: timestamppb.New(recordedAt)})
			},
			requestID: tripID, want: wantPosition,
			check: func(t *testing.T, stub *tripUseCases) {
				t.Helper()
				assert.Equal(t, positionInput, stub.positionInput)
			},
		},
		{
			name: "ListPositions",
			call: func(ctx context.Context, s *grpctransport.Server, id string) (proto.Message, error) {
				return s.ListPositions(ctx, &tripv1.ListPositionsRequest{TripId: id, From: timestamppb.New(startedAt), Limit: 10})
			},
			requestID: tripID, want: &tripv1.ListPositionsResponse{Positions: []*tripv1.Position{wantPosition}},
			check: func(t *testing.T, stub *tripUseCases) {
				t.Helper()
				assert.Equal(t, trip.PositionFilter{From: &startedAt, Limit: 10}, stub.filter)
			},
		},
	}
	statusCases := []struct {
		name string
		err  error
		code codes.Code
	}{
		{"validation", &trip.ValidationError{Field: "input", Reason: "invalid"}, codes.InvalidArgument},
		{"not_found", trip.ErrTripNotFound, codes.NotFound},
		{"completed", trip.ErrTripCompleted, codes.FailedPrecondition},
		{"driver_busy", trip.ErrDriverBusy, codes.AlreadyExists},
		{"internal", errors.New("repository failed"), codes.Internal},
	}

	for _, method := range methods {
		t.Run(method.name, func(t *testing.T) {
			id := method.requestID.String()
			t.Run("success", func(t *testing.T) {
				stub := &tripUseCases{trip: method.responseTrip, position: storedPosition}
				got, err := method.call(t.Context(), newTripServer(stub), id)
				require.NoError(t, err)
				assert.True(t, proto.Equal(method.want, got), "want %v, got %v", method.want, got)
				assert.True(t, stub.called)
				if method.requestID == tripID {
					assert.Equal(t, tripID, stub.tripID)
				}
				if method.check != nil {
					method.check(t, stub)
				}
			})
			t.Run("invalid_uuid", func(t *testing.T) {
				stub := &tripUseCases{}
				_, err := method.call(t.Context(), newTripServer(stub), "not a UUID")
				assert.Equal(t, codes.InvalidArgument, status.Code(err))
				assert.False(t, stub.called)
			})
			for _, tc := range statusCases {
				t.Run(tc.name, func(t *testing.T) {
					stub := &tripUseCases{err: fmt.Errorf("use case: %w", tc.err)}
					_, err := method.call(t.Context(), newTripServer(stub), id)
					assert.Equal(t, tc.code, status.Code(err))
					assert.True(t, stub.called)
				})
			}
		})
	}
}
