package interceptors

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const meterName = "github.com/StasanDev/avitoLabs/internal/grpc/interceptors"

var bucketBoundaries = []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10}

type grpcMetrics struct {
	requestDuration metric.Float64Histogram
}

func newMetrics(meterProvider metric.MeterProvider) (*grpcMetrics, error) {
	requestDuration, err := meterProvider.Meter(meterName).Float64Histogram(
		"rpc.server.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of gRPC server requests."),
		metric.WithExplicitBucketBoundaries(bucketBoundaries...),
	)
	if err != nil {
		return nil, fmt.Errorf("create gRPC request duration metric: %w", err)
	}
	return &grpcMetrics{
		requestDuration: requestDuration,
	}, nil
}

func (m *grpcMetrics) unary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	startedAt := time.Now()
	response, err := handler(ctx, req)

	m.recordDuration(ctx, info.FullMethod, status.Code(err), startedAt)
	return response, err
}

func (m *grpcMetrics) stream(service any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	startedAt := time.Now()
	err := handler(service, stream)

	m.recordDuration(stream.Context(), info.FullMethod, streamStatusCode(err), startedAt)
	return err
}

func (m *grpcMetrics) recordDuration(ctx context.Context, method string, code codes.Code, startedAt time.Time) {
	m.requestDuration.Record(
		ctx,
		time.Since(startedAt).Seconds(),
		metric.WithAttributes(
			attribute.String("rpc.method", method),
			attribute.String("rpc.grpc.status_code", code.String()),
		),
	)
}
