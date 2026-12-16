package watch_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/position/watch"
	finishrpc "github.com/StasanDev/avitoLabs/internal/grpc/trip/finish"
	"github.com/StasanDev/avitoLabs/internal/infra/positionstream"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type activeTripGetter struct{}

func (activeTripGetter) GetTrip(_ context.Context, id uuid.UUID) (trip.Trip, error) {
	return trip.Trip{ID: id, Status: trip.TripStatusActive}, nil
}

type watchServer struct {
	tripv1.UnimplementedTripServiceServer
	watch  *watch.Handler
	finish *finishrpc.Handler
}

func (s watchServer) WatchTripPositions(req *tripv1.WatchTripPositionsRequest, stream tripv1.TripService_WatchTripPositionsServer) error {
	return s.watch.WatchTripPositions(req, stream)
}

func (s watchServer) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	return s.finish.FinishTrip(ctx, req)
}

type finishStub struct {
	hub *positionstream.Hub
}

func (s finishStub) FinishTrip(_ context.Context, id uuid.UUID) (trip.Trip, error) {
	s.hub.CloseTrip(id)
	return trip.Trip{ID: id, Status: trip.TripStatusCompleted}, nil
}

func startWatchServer(t *testing.T, hub *positionstream.Hub, options ...grpc.ServerOption) tripv1.TripServiceClient {
	t.Helper()
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer(options...)
	logger := slog.New(slog.DiscardHandler)
	tripv1.RegisterTripServiceServer(server, watchServer{
		watch: watch.NewHandler(activeTripGetter{}, hub, logger), finish: finishrpc.NewHandler(finishStub{hub: hub}, logger),
	})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		server.Stop()
		<-stopped
	})
	conn, err := grpc.NewClient("passthrough:///watch", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, conn.Close()) })
	return tripv1.NewTripServiceClient(conn)
}

func subscribe(t *testing.T, ctx context.Context, client tripv1.TripServiceClient, tripID uuid.UUID) tripv1.TripService_WatchTripPositionsClient {
	t.Helper()
	stream, err := client.WatchTripPositions(ctx, &tripv1.WatchTripPositionsRequest{TripId: tripID.String()})
	require.NoError(t, err)
	_, err = stream.Header()
	require.NoError(t, err)
	return stream
}

func TestWatchTripPositionsDeliversToAllSubscribersAndClosesOnFinish(t *testing.T) {
	hub := positionstream.NewHub()
	client := startWatchServer(t, hub)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tripID := uuid.New()
	first, second := subscribe(t, ctx, client, tripID), subscribe(t, ctx, client, tripID)
	pos := trip.TripPosition{ID: 42, TripID: tripID, TripPositionInput: trip.TripPositionInput{
		Coordinates: trip.Coordinates{Latitude: 59.9, Longitude: 30.3}, RecordedAt: time.Now().UTC(),
	}}
	hub.Publish(pos)
	for _, stream := range []tripv1.TripService_WatchTripPositionsClient{first, second} {
		got, err := stream.Recv()
		require.NoError(t, err)
		assert.Equal(t, pos.ID, got.GetId())
		assert.Equal(t, tripID.String(), got.GetTripId())
		assert.Equal(t, pos.Coordinates.Latitude, got.GetCoordinates().GetLatitude())
		assert.Equal(t, pos.Coordinates.Longitude, got.GetCoordinates().GetLongitude())
		assert.Equal(t, pos.RecordedAt, got.GetRecordedAt().AsTime())
	}

	finished, err := client.FinishTrip(ctx, &tripv1.FinishTripRequest{TripId: tripID.String()})
	require.NoError(t, err)
	assert.Equal(t, tripv1.TripStatus_TRIP_STATUS_COMPLETED, finished.GetStatus())
	for _, stream := range []tripv1.TripService_WatchTripPositionsClient{first, second} {
		_, err := stream.Recv()
		require.ErrorIs(t, err, io.EOF)
	}
}

type blockedSender struct {
	grpc.ServerStream
	started chan struct{}
}

func (s blockedSender) SendMsg(any) error {
	close(s.started)
	<-s.Context().Done()
	return s.Context().Err()
}

func TestWatchTripPositionsDisconnectsSlowSubscriber(t *testing.T) {
	hub := positionstream.NewHub()
	started := make(chan struct{})
	client := startWatchServer(t, hub, grpc.StreamInterceptor(func(srv any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if metadata.ValueFromIncomingContext(stream.Context(), "slow-client") != nil {
			stream = blockedSender{ServerStream: stream, started: started}
		}
		return handler(srv, stream)
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tripID := uuid.New()
	slow := subscribe(t, metadata.AppendToOutgoingContext(ctx, "slow-client", "true"), client, tripID)
	fast := subscribe(t, ctx, client, tripID)
	pos := trip.TripPosition{ID: 1, TripID: tripID}
	hub.Publish(pos)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("slow stream never reached SendMsg")
	}
	got, err := fast.Recv()
	require.NoError(t, err)
	assert.Equal(t, pos.ID, got.GetId())

	for id := int64(2); id <= 65; id++ {
		pos.ID = id
		hub.Publish(pos)
		got, err := fast.Recv()
		require.NoError(t, err)
		require.Equal(t, id, got.GetId())
	}
	_, err = slow.Recv()
	require.Equal(t, codes.ResourceExhausted, status.Code(err), "slow stream: %v", err)
	hub.CloseTrip(tripID)
	_, err = fast.Recv()
	require.ErrorIs(t, err, io.EOF)
}

func TestWatchTripPositionsReturnsAfterClientDisconnect(t *testing.T) {
	hub := positionstream.NewHub()
	finished := make(chan error, 1)
	client := startWatchServer(t, hub, grpc.StreamInterceptor(func(srv any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		err := handler(srv, stream)
		finished <- err
		return err
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	clientCtx, disconnect := context.WithCancel(ctx)
	defer disconnect()
	stream := subscribe(t, clientCtx, client, uuid.New())
	disconnect()
	_, err := stream.Recv()
	require.Equal(t, codes.Canceled, status.Code(err))
	select {
	case err := <-finished:
		require.Equal(t, codes.Canceled, status.Code(err))
	case <-ctx.Done():
		t.Fatal("watch handler did not exit after the client disconnected")
	}
}
