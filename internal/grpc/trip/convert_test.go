package trip_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/StasanDev/avitoLabs/internal/domain/trip"
	grpctrip "github.com/StasanDev/avitoLabs/internal/grpc/trip"
)

func TestTripToProtoOmitsNilAndZeroTimes(t *testing.T) {
	zero := time.Time{}
	for _, tc := range []struct {
		name string
		at   *time.Time
	}{
		{name: "nil optional times"},
		{name: "zero optional times", at: &zero},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := grpctrip.ToProto(trip.Trip{FinishedAt: tc.at, LastPositionAt: tc.at})
			assert.Nil(t, got.GetStartedAt())
			assert.Nil(t, got.GetFinishedAt())
			assert.Nil(t, got.GetLastPositionAt())
		})
	}
}
