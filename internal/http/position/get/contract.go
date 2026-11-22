//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

package get

import (
	"context"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

type getter interface {
	Get(ctx context.Context, tripID uuid.UUID) ([]trip.TripPosition, error)
}
