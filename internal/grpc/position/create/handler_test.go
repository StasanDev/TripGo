package create_test

import (
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/position/create"
)

func TestAddPositionRejectsNilRecordedAt(t *testing.T) {
	handler := create.NewHandler(nil, slog.New(slog.DiscardHandler))
	_, err := handler.AddPosition(t.Context(), &tripv1.AddPositionRequest{
		TripId: uuid.NewString(), Coordinates: &tripv1.CoordinatesInput{Latitude: proto.Float64(0), Longitude: proto.Float64(0)},
	})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}
