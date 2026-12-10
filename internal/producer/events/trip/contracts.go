package tripevents

import (
	"context"

	"github.com/twmb/franz-go/pkg/kgo"
)

type producer interface {
	Produce(context.Context, *kgo.Record) error
}

type messagingMetrics interface {
	AddEventPublished(ctx context.Context, eventType, result string)
}
