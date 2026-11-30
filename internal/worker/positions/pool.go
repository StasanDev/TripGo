package positions

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"
)

type Pool struct {
	workersCount  int
	scanBatchSize int
	queue         *queue
	repo          staleTripLister
	service       pushService
	logger        *slog.Logger
	metrics       positionRecorder
	tracer        trace.Tracer
	activeWorkers atomic.Int64

	scanCancel    context.CancelFunc
	workersCancel context.CancelFunc
	scannerDone   chan struct{}
	workersDone   chan struct{}
}

func NewPool(
	logger *slog.Logger,
	workersCount, queueCapacity, scanBatchSize int,
	repo staleTripLister,
	service pushService,
	metrics positionRecorder,
	tracer trace.Tracer,
) *Pool {
	return &Pool{
		workersCount:  workersCount,
		scanBatchSize: scanBatchSize,
		queue:         newQueue(queueCapacity),
		repo:          repo,
		service:       service,
		logger:        logger,
		metrics:       metrics,
		tracer:        tracer,
	}
}

func (p *Pool) Cancel(tripID uuid.UUID) bool {
	return p.queue.cancel(tripID)
}

func (p *Pool) QueueSize() int64 {
	p.queue.mu.Lock()
	defer p.queue.mu.Unlock()
	return int64(p.queue.items.Len())
}

func (p *Pool) ActiveWorkers() int64 {
	return p.activeWorkers.Load()
}

func (p *Pool) Start(ctx context.Context, ticker <-chan time.Time) {
	scanCtx, scanCancel := context.WithCancel(ctx)
	p.scanCancel = scanCancel
	p.scannerDone = make(chan struct{})
	go func() {
		defer close(p.scannerDone)
		p.runScanner(scanCtx, ticker)
	}()

	workersCtx, workersCancel := context.WithCancel(ctx)
	p.workersCancel = workersCancel
	p.workersDone = make(chan struct{})
	stopQueueClose := context.AfterFunc(workersCtx, p.queue.close)

	var wg sync.WaitGroup
	for range p.workersCount {
		wg.Go(func() {
			p.runWorker(workersCtx)
		})
	}

	go func() {
		defer close(p.workersDone)
		defer stopQueueClose()
		wg.Wait()
	}()
}

func (p *Pool) Shutdown(ctx context.Context) error {
	p.scanCancel()

	select {
	case <-p.scannerDone:
	case <-ctx.Done():
		p.workersCancel()
		p.queue.close()
		return ctx.Err()
	}

	p.queue.close()
	defer p.workersCancel()
	select {
	case <-p.workersDone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
