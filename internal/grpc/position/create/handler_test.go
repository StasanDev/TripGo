package create_test

import (
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/position/create"
)

func TestAddPositionRejectsNilRecordedAt(t *testing.T) {
	handler := create.NewHandler(nil, slog.New(slog.DiscardHandler))
	_, err := handler.AddPosition(t.Context(), &tripv1.AddPositionRequest{
		TripId: uuid.NewString(), Coordinates: &tripv1.Coordinates{},
	})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}
