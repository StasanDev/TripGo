package get_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	"github.com/StasanDev/avitoLabs/internal/grpc/position/get"
)

type listStub struct {
	filter trip.PositionFilter
}

func (s *listStub) List(_ context.Context, _ uuid.UUID, filter trip.PositionFilter) ([]trip.TripPosition, error) {
	s.filter = filter
	return nil, nil
}

func TestListPositionsConvertsAbsentAndZeroTimestamps(t *testing.T) {
	stub := &listStub{}
	handler := get.NewHandler(stub, slog.New(slog.DiscardHandler))
	request := &tripv1.ListPositionsRequest{TripId: uuid.NewString()}
	_, err := handler.ListPositions(t.Context(), request)
	require.NoError(t, err)
	assert.Nil(t, stub.filter.From)
	assert.Nil(t, stub.filter.To)

	request.From = &timestamppb.Timestamp{}
	_, err = handler.ListPositions(t.Context(), request)
	require.NoError(t, err)
	require.NotNil(t, stub.filter.From)
	assert.Equal(t, int64(0), stub.filter.From.Unix())
	assert.Nil(t, stub.filter.To)
}
