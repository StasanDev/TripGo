package positionstream

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

const bufferSize = 32

var ErrSlowSubscriber = errors.New("position stream buffer is full")

type subscription struct {
	updates chan trip.TripPosition
	cancel  context.CancelCauseFunc
}

type Hub struct {
	mu          sync.Mutex
	subscribers map[uuid.UUID]map[*subscription]struct{}
	closed      bool
}

func NewHub() *Hub {
	return &Hub{subscribers: make(map[uuid.UUID]map[*subscription]struct{})}
}

func (h *Hub) Subscribe(ctx context.Context, tripID uuid.UUID) (<-chan trip.TripPosition, context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	sub := &subscription{updates: make(chan trip.TripPosition, bufferSize), cancel: cancel}

	h.mu.Lock()
	if h.closed {
		cancel(nil)
	} else {
		if h.subscribers[tripID] == nil {
			h.subscribers[tripID] = make(map[*subscription]struct{})
		}
		h.subscribers[tripID][sub] = struct{}{}
	}
	h.mu.Unlock()

	return sub.updates, ctx, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.remove(tripID, sub)
		cancel(nil)
	}
}

func (h *Hub) Publish(pos trip.TripPosition) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for sub := range h.subscribers[pos.TripID] {
		select {
		case sub.updates <- pos:
		default:
			h.remove(pos.TripID, sub)
			sub.cancel(ErrSlowSubscriber)
		}
	}
}

func (h *Hub) CloseTrip(tripID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closeTrip(tripID)
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for tripID := range h.subscribers {
		h.closeTrip(tripID)
	}
}

func (h *Hub) closeTrip(tripID uuid.UUID) {
	for sub := range h.subscribers[tripID] {
		sub.cancel(nil)
	}
	delete(h.subscribers, tripID)
}

func (h *Hub) remove(tripID uuid.UUID, sub *subscription) {
	subs := h.subscribers[tripID]
	delete(subs, sub)
	if len(subs) == 0 {
		delete(h.subscribers, tripID)
	}
}
