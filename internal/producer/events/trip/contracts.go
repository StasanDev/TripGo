//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

package tripevents

import (
	"context"

	"github.com/twmb/franz-go/pkg/kgo"
)

type (
	producer interface {
		Produce(context.Context, *kgo.Record) error
	}

	messagingMetrics interface {
		AddEventPublished(ctx context.Context, eventType, result string)
	}
)
