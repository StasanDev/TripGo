package positions

import (
	"container/heap"
	"sync"

	"github.com/google/uuid"
)

type enqueueResult string

const (
	duplicate enqueueResult = "duplicate"
	dropped   enqueueResult = "dropped"
	queued    enqueueResult = "queued"
)

type queue struct {
	mu       *sync.Mutex
	mapa     map[uuid.UUID]*task
	items    taskHeap
	capasity int
	notEmpty *sync.Cond
	closed   bool
}

func newQueue(capasity int) *queue {
	var mu sync.Mutex
	return &queue{
		mu:       &mu,
		mapa:     make(map[uuid.UUID]*task, capasity),
		items:    make(taskHeap, 0, capasity),
		capasity: capasity,
		notEmpty: sync.NewCond(&mu),
		closed:   false,
	}
}

func (q *queue) tryEnqueue(item task) (enqueueResult, *task) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closed {
		return dropped, nil
	}

	if _, ok := q.mapa[item.TripID]; ok {
		return duplicate, nil
	}

	var fresh int
	var evicted *task
	if q.items.Len() == q.capasity {
		for i := range q.items {
			if q.items[i].LastActivityAt.After(q.items[fresh].LastActivityAt) {
				fresh = i
			}
		}
		if !item.LastActivityAt.Before(q.items[fresh].LastActivityAt) {
			return dropped, nil
		}
		evicted = heap.Remove(&q.items, fresh).(*task)
		delete(q.mapa, evicted.TripID)
	}

	heap.Push(&q.items, &item)
	q.mapa[item.TripID] = &item

	q.notEmpty.Signal()
	return queued, evicted
}

func (q *queue) pop() *task {
	q.mu.Lock()
	defer q.mu.Unlock()

	for q.items.Len() == 0 && !q.closed {
		q.notEmpty.Wait()
	}

	if q.items.Len() == 0 {
		return nil
	} else {
		item := heap.Pop(&q.items)
		return item.(*task)
	}
}

func (q *queue) cancel(tripID uuid.UUID) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	item, ok := q.mapa[tripID]
	if !ok {
		return false
	}

	for i, pending := range q.items {
		if pending == item {
			heap.Remove(&q.items, i)
			delete(q.mapa, tripID)
			return true
		}
	}
	return false
}

func (q *queue) done(item *task) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.mapa[item.TripID] == item {
		delete(q.mapa, item.TripID)
	}
}

func (q *queue) close() {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.closed = true
	q.notEmpty.Broadcast()
}
