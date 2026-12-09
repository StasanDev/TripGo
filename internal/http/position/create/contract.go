//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

package create

import (
	"context"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
)

type creator interface {
	Create(ctx context.Context, tripId uuid.UUID, input trip.TripPositionInput) (trip.TripPosition, error)
}
