package grpc

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	pushv1 "github.com/StasanDev/avitoLabs/internal/generated/push/v1"
)

var bucketBoundaries = []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10}

type PushGRPCClient struct {
	connection     *grpc.ClientConn
	client         pushv1.PushServiceClient
	requestTimeout time.Duration
	requests       metric.Int64Counter
	duration       metric.Float64Histogram
}

func NewPushGRPCClient(
	address string,
	requestTimeout time.Duration,
	meter metric.Meter,
	tracerProvider trace.TracerProvider,
) (*PushGRPCClient, error) {
	connection, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(tracerProvider),
			otelgrpc.WithMeterProvider(metricnoop.NewMeterProvider()),
			otelgrpc.WithPropagators(otel.GetTextMapPropagator()),
		)),
	)
	if err != nil {
		return nil, fmt.Errorf("create push gRPC connection: %w", err)
	}

	requests, err := meter.Int64Counter("tripgo.push.requests")
	if err != nil {
		_ = connection.Close()
		return nil, fmt.Errorf("create push request counter: %w", err)
	}
	duration, err := meter.Float64Histogram(
		"rpc.client.duration",
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(bucketBoundaries...),
	)
	if err != nil {
		_ = connection.Close()
		return nil, fmt.Errorf("create push request duration histogram: %w", err)
	}

	return &PushGRPCClient{
		connection:     connection,
		client:         pushv1.NewPushServiceClient(connection),
		requestTimeout: requestTimeout,
		requests:       requests,
		duration:       duration,
	}, nil
}

func (c *PushGRPCClient) RequestPosition(ctx context.Context, tripID, driverID uuid.UUID) error {
	data := map[string]string{"trip_id": tripID.String()}

	request := pushv1.SendPushRequest{
		RequestId:   uuid.NewString(),
		Data:        data,
		RecipientId: driverID.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
	}

	callCtx, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()

	startedAt := time.Now()
	_, err := c.client.SendPush(callCtx, &request)
	code := status.Code(err)
	attributes := metric.WithAttributes(
		attribute.String("rpc.method", pushv1.PushService_SendPush_FullMethodName),
		attribute.String("rpc.grpc.status_code", code.String()),
	)

	c.requests.Add(ctx, 1, attributes)
	c.duration.Record(ctx, time.Since(startedAt).Seconds(), attributes)

	if err != nil {
		return fmt.Errorf("send position request: %w", err)
	}
	return nil
}

func (c *PushGRPCClient) Close() error {
	return c.connection.Close()
}
