package positions

type taskHeap []*task

func (h taskHeap) Less(i, j int) bool {
	return h[i].LastActivityAt.Before(h[j].LastActivityAt)
}

func (h taskHeap) Len() int {
	return len(h)
}

func (h taskHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *taskHeap) Push(x any) {
	*h = append(*h, x.(*task))
}

func (h *taskHeap) Pop() any {
	items := *h
	last := len(items) - 1
	item := items[last]
	items[last] = nil
	*h = items[:last]
	return item
}


