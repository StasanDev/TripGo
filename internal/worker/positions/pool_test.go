package positions

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/goleak"
	"go.uber.org/mock/gomock"

	"github.com/StasanDev/avitoLabs/internal/model"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestPoolDeduplicatesPendingTripAcrossTicks(t *testing.T) {
	withPool(t, 1, 2, func(t *testing.T, f *poolFixture) {
		trips := staleTrips(2)
		releasePush := make(chan struct{})
		f.expectTrips(trips...).Times(2)
		f.expectStaleCheck(queued).Times(2)
		f.expectStaleCheck(duplicate).Times(2)
		f.expectPush(trips[0]).DoAndReturn(waitForPush(releasePush))
		f.expectPush(trips[1]).Return(nil)

		f.tick()
		require.EqualValues(t, 1, f.pool.QueueSize())
		f.tick()
		require.EqualValues(t, 1, f.pool.QueueSize())

		close(releasePush)
		synctest.Wait()
		require.Zero(t, f.pool.QueueSize())
	})
}

func TestPoolCancelsQueuedRequestWhenPositionArrives(t *testing.T) {
	withPool(t, 1, 2, func(t *testing.T, f *poolFixture) {
		trips := staleTrips(2)
		releasePush := make(chan struct{})
		f.expectTrips(trips...)
		f.expectStaleCheck(queued).Times(2)
		f.expectPush(trips[0]).DoAndReturn(waitForPush(releasePush))

		f.tick()
		require.EqualValues(t, 1, f.pool.QueueSize())
		require.True(t, f.pool.Cancel(trips[1].TripID))

		close(releasePush)
		synctest.Wait()
		require.Zero(t, f.pool.QueueSize())
	})
}

func TestPoolDropsOnOverflowWithoutBlockingScanner(t *testing.T) {
	withPool(t, 1, 1, func(t *testing.T, f *poolFixture) {
		trips := staleTrips(3)
		releasePush := make(chan struct{})
		gomock.InOrder(f.expectTrips(trips[0]), f.expectTrips(trips[1:]...))
		f.expectStaleCheck(queued).Times(2)
		f.expectStaleCheck(dropped)
		f.expectPush(trips[0]).DoAndReturn(waitForPush(releasePush))
		f.expectPush(trips[1]).Return(nil)

		f.tick()
		f.tick()
		require.Equal(t, 2, f.completedScans)
		require.EqualValues(t, 1, f.pool.QueueSize())

		close(releasePush)
		synctest.Wait()
	})
}

func TestPoolProcessesTasksWithConfiguredWorkerCount(t *testing.T) {
	const workers = 2
	withPool(t, workers, 3, func(t *testing.T, f *poolFixture) {
		trips := staleTrips(3)
		releasePush := make(chan struct{})
		f.expectTrips(trips...)
		f.expectStaleCheck(queued).Times(len(trips))
		for _, trip := range trips {
			f.expectPush(trip).DoAndReturn(waitForPush(releasePush))
		}

		f.tick()
		require.EqualValues(t, workers, f.pool.ActiveWorkers())
		require.EqualValues(t, len(trips)-workers, f.pool.QueueSize())

		close(releasePush)
		synctest.Wait()
		require.Zero(t, f.pool.QueueSize())
		require.Zero(t, f.pool.ActiveWorkers())
	})
}

func TestPoolStopsOnContextCancellation(t *testing.T) {
	withPool(t, 2, 1, func(t *testing.T, f *poolFixture) {
		synctest.Wait()
		f.cancel()
		synctest.Wait()

		select {
		case <-f.pool.scannerDone:
		default:
			t.Fatal("scanner did not stop after context cancellation")
		}
		select {
		case <-f.pool.workersDone:
		default:
			t.Fatal("workers did not stop after context cancellation")
		}
	})
}

func TestPoolContinuesAfterPushError(t *testing.T) {
	withPool(t, 1, 2, func(t *testing.T, f *poolFixture) {
		trips := staleTrips(2)
		pushErr := errors.New("push unavailable")
		f.expectTrips(trips...)
		f.expectStaleCheck(queued).Times(2)
		gomock.InOrder(
			f.expectPush(trips[0]).Return(pushErr),
			f.recorder.EXPECT().RecordPositionRequest(gomock.Any(), gomock.Any(), pushErr),
			f.expectPush(trips[1]).Return(nil),
		)

		f.tick()
	})
}

func TestPoolContinuesAfterPushPanic(t *testing.T) {
	withPool(t, 1, 2, func(t *testing.T, f *poolFixture) {
		trips := staleTrips(2)
		gomock.InOrder(f.expectTrips(trips...), f.expectTrips(trips[0]))
		f.expectStaleCheck(queued).Times(3)
		gomock.InOrder(
			f.expectPush(trips[0]).DoAndReturn(func(context.Context, uuid.UUID, uuid.UUID) error {
				panic("push panicked")
			}),
			f.recorder.EXPECT().RecordPositionRequest(gomock.Any(), gomock.Any(), gomock.Not(gomock.Nil())),
			f.expectPush(trips[1]).Return(nil),
			f.expectPush(trips[0]).Return(nil),
		)

		f.tick()
		require.Zero(t, f.pool.ActiveWorkers())
		require.NotContains(t, f.pool.queue.mapa, trips[0].TripID)

		f.tick()
		require.Zero(t, f.pool.QueueSize())
		require.Zero(t, f.pool.ActiveWorkers())
	})
}

const scanBatchSize = 100

type poolFixture struct {
	pool           *Pool
	ticker         chan time.Time
	cancel         context.CancelFunc
	repo           *MockstaleTripLister
	push           *MockpushService
	recorder       *MockpositionRecorder
	completedScans int
}

func withPool(t *testing.T, workers, capacity int, run func(*testing.T, *poolFixture)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctrl := gomock.NewController(t)
		ctx, cancel := context.WithCancel(t.Context())
		fixture := &poolFixture{
			ticker:   make(chan time.Time),
			cancel:   cancel,
			repo:     NewMockstaleTripLister(ctrl),
			push:     NewMockpushService(ctrl),
			recorder: NewMockpositionRecorder(ctrl),
		}
		fixture.recorder.EXPECT().RecordStaleRowsRead(gomock.Any(), gomock.Any()).Do(func(context.Context, int64) {
			fixture.completedScans++
		}).AnyTimes()
		fixture.recorder.EXPECT().RecordPositionRequest(gomock.Any(), gomock.Any(), nil).AnyTimes()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		tracer := noop.NewTracerProvider().Tracer("test")
		fixture.pool = NewPool(logger, workers, capacity, scanBatchSize, fixture.repo, fixture.push, fixture.recorder, tracer)
		fixture.pool.Start(ctx, fixture.ticker)
		defer func() {
			cancel()
			require.NoError(t, fixture.pool.Shutdown(t.Context()))
		}()

		run(t, fixture)
	})
}

func (f *poolFixture) tick() {
	f.ticker <- time.Time{}
	synctest.Wait()
}

func (f *poolFixture) expectTrips(trips ...model.StaleTrip) *gomock.Call {
	return f.repo.EXPECT().ListStaleTrips(gomock.Any(), nil, scanBatchSize).Return(trips, nil)
}

func (f *poolFixture) expectStaleCheck(result enqueueResult) *gomock.Call {
	return f.recorder.EXPECT().RecordStaleCheck(gomock.Any(), string(result))
}

func (f *poolFixture) expectPush(trip model.StaleTrip) *gomock.Call {
	return f.push.EXPECT().RequestPosition(gomock.Any(), trip.TripID, trip.DriverID)
}

func staleTrips(count int) []model.StaleTrip {
	trips := make([]model.StaleTrip, count)
	for i := range trips {
		trips[i] = model.StaleTrip{
			TripID:         uuid.New(),
			DriverID:       uuid.New(),
			LastActivityAt: time.Unix(int64(i), 0),
		}
	}
	return trips
}

func waitForPush(release <-chan struct{}) func(context.Context, uuid.UUID, uuid.UUID) error {
	return func(ctx context.Context, _, _ uuid.UUID) error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
