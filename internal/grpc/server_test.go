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
	"go.uber.org/mock/gomock"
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

//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}
type tripUseCases interface {
	CreateTrip(context.Context, trip.TripInput) (trip.Trip, bool, error)
	GetTrip(context.Context, uuid.UUID) (trip.Trip, error)
	FinishTrip(context.Context, uuid.UUID) (trip.Trip, error)
	Create(context.Context, uuid.UUID, trip.TripPositionInput) (trip.TripPosition, error)
	List(context.Context, uuid.UUID, trip.PositionFilter) ([]trip.TripPosition, error)
}

func newTripServer(useCases tripUseCases) *grpctransport.Server {
	logger := slog.New(slog.DiscardHandler)
	return grpctransport.NewServer(tripcreate.NewHandler(useCases, logger), tripget.NewHandler(useCases, logger),
		tripfinish.NewHandler(useCases, logger), positioncreate.NewHandler(useCases, logger), positionget.NewHandler(useCases, logger), nil)
}

func coordinatesInput(lat, lon float64) *tripv1.CoordinatesInput {
	return &tripv1.CoordinatesInput{Latitude: &lat, Longitude: &lon}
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
		name      string
		call      func(context.Context, *grpctransport.Server, string) (proto.Message, error)
		requestID uuid.UUID
		want      proto.Message
		expect    func(*MocktripUseCases, error)
	}{
		{
			name: "CreateTrip",
			call: func(ctx context.Context, s *grpctransport.Server, id string) (proto.Message, error) {
				return s.CreateTrip(ctx, &tripv1.CreateTripRequest{
					UserId: userID.String(), DriverId: id,
					StartPoint: coordinatesInput(59.9, 30.3), EndPoint: coordinatesInput(59.8, 30.4), Price: proto.Int64(1450),
				})
			},
			requestID: driverID, want: wantActive,
			expect: func(m *MocktripUseCases, err error) {
				m.EXPECT().CreateTrip(gomock.Any(), input).Return(active, false, err)
			},
		},
		{
			name: "GetTrip",
			call: func(ctx context.Context, s *grpctransport.Server, id string) (proto.Message, error) {
				return s.GetTrip(ctx, &tripv1.GetTripRequest{TripId: id})
			},
			requestID: tripID, want: wantActive,
			expect: func(m *MocktripUseCases, err error) {
				m.EXPECT().GetTrip(gomock.Any(), tripID).Return(active, err)
			},
		},
		{
			name: "FinishTrip",
			call: func(ctx context.Context, s *grpctransport.Server, id string) (proto.Message, error) {
				return s.FinishTrip(ctx, &tripv1.FinishTripRequest{TripId: id})
			},
			requestID: tripID, want: wantCompleted,
			expect: func(m *MocktripUseCases, err error) {
				m.EXPECT().FinishTrip(gomock.Any(), tripID).Return(completed, err)
			},
		},
		{
			name: "AddPosition",
			call: func(ctx context.Context, s *grpctransport.Server, id string) (proto.Message, error) {
				return s.AddPosition(ctx, &tripv1.AddPositionRequest{TripId: id, Coordinates: coordinatesInput(59.9, 30.3), RecordedAt: timestamppb.New(recordedAt)})
			},
			requestID: tripID, want: wantPosition,
			expect: func(m *MocktripUseCases, err error) {
				m.EXPECT().Create(gomock.Any(), tripID, positionInput).Return(storedPosition, err)
			},
		},
		{
			name: "ListPositions",
			call: func(ctx context.Context, s *grpctransport.Server, id string) (proto.Message, error) {
				return s.ListPositions(ctx, &tripv1.ListPositionsRequest{TripId: id, From: timestamppb.New(startedAt), Limit: 10})
			},
			requestID: tripID, want: &tripv1.ListPositionsResponse{Positions: []*tripv1.Position{wantPosition}},
			expect: func(m *MocktripUseCases, err error) {
				m.EXPECT().List(gomock.Any(), tripID, trip.PositionFilter{From: &startedAt, Limit: 10}).Return([]trip.TripPosition{storedPosition}, err)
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
		{"idempotency_conflict", trip.ErrIdempotencyConflict, codes.AlreadyExists},
		{"internal", errors.New("repository failed"), codes.Internal},
	}

	for _, method := range methods {
		t.Run(method.name, func(t *testing.T) {
			id := method.requestID.String()
			t.Run("success", func(t *testing.T) {
				useCases := NewMocktripUseCases(gomock.NewController(t))
				method.expect(useCases, nil)
				got, err := method.call(t.Context(), newTripServer(useCases), id)
				require.NoError(t, err)
				assert.True(t, proto.Equal(method.want, got), "want %v, got %v", method.want, got)
			})
			t.Run("invalid_uuid", func(t *testing.T) {
				useCases := NewMocktripUseCases(gomock.NewController(t))
				_, err := method.call(t.Context(), newTripServer(useCases), "not a UUID")
				assert.Equal(t, codes.InvalidArgument, status.Code(err))
			})
			for _, tc := range statusCases {
				t.Run(tc.name, func(t *testing.T) {
					useCases := NewMocktripUseCases(gomock.NewController(t))
					method.expect(useCases, fmt.Errorf("use case: %w", tc.err))
					_, err := method.call(t.Context(), newTripServer(useCases), id)
					assert.Equal(t, tc.code, status.Code(err))
				})
			}
		})
	}
}

func roundTripProto(t *testing.T, req proto.Message) {
	t.Helper()
	data, err := proto.Marshal(req)
	require.NoError(t, err)
	proto.Reset(req)
	require.NoError(t, proto.Unmarshal(data, req))
}

func TestCreateTripFieldPresence(t *testing.T) {
	for _, tc := range []struct {
		name string
		omit func(*tripv1.CreateTripRequest)
	}{
		{"explicit zeros", nil},
		{"price", func(r *tripv1.CreateTripRequest) { r.Price = nil }},
		{"start_point.latitude", func(r *tripv1.CreateTripRequest) { r.StartPoint.Latitude = nil }},
		{"start_point.longitude", func(r *tripv1.CreateTripRequest) { r.StartPoint.Longitude = nil }},
		{"end_point.latitude", func(r *tripv1.CreateTripRequest) { r.EndPoint.Latitude = nil }},
		{"end_point.longitude", func(r *tripv1.CreateTripRequest) { r.EndPoint.Longitude = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMocktripUseCases(gomock.NewController(t))
			req := &tripv1.CreateTripRequest{
				UserId: uuid.NewString(), DriverId: uuid.NewString(),
				StartPoint: coordinatesInput(0, 0), EndPoint: coordinatesInput(0, 0), Price: proto.Int64(0),
			}
			if tc.omit != nil {
				tc.omit(req)
			} else {
				input := trip.TripInput{UserID: uuid.MustParse(req.UserId), DriverID: uuid.MustParse(req.DriverId)}
				require.NoError(t, input.Validate())
				useCases.EXPECT().CreateTrip(gomock.Any(), input).Return(trip.Trip{TripInput: input}, false, nil)
			}
			roundTripProto(t, req)
			_, err := newTripServer(useCases).CreateTrip(t.Context(), req)
			if tc.omit != nil {
				assert.Equal(t, codes.InvalidArgument, status.Code(err))
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestAddPositionFieldPresence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		coords *tripv1.CoordinatesInput
		want   codes.Code
	}{
		{"explicit zeros", coordinatesInput(0, 0), codes.OK},
		{"missing latitude", &tripv1.CoordinatesInput{Longitude: proto.Float64(0)}, codes.InvalidArgument},
		{"missing longitude", &tripv1.CoordinatesInput{Latitude: proto.Float64(0)}, codes.InvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useCases := NewMocktripUseCases(gomock.NewController(t))
			req := &tripv1.AddPositionRequest{
				TripId: uuid.NewString(), Coordinates: tc.coords, RecordedAt: timestamppb.Now(),
			}
			roundTripProto(t, req)
			if tc.want == codes.OK {
				input := trip.TripPositionInput{RecordedAt: req.RecordedAt.AsTime()}
				useCases.EXPECT().Create(gomock.Any(), uuid.MustParse(req.TripId), input).Return(trip.TripPosition{TripPositionInput: input}, nil)
			}
			_, err := newTripServer(useCases).AddPosition(t.Context(), req)
			assert.Equal(t, tc.want, status.Code(err))
		})
	}
}
