package interceptors

import (
	"log/slog"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
)

func ServerOptions(
	logger *slog.Logger,
	tracerProvider trace.TracerProvider,
	meterProvider metric.MeterProvider,
) ([]grpc.ServerOption, error) {
	metrics, err := newMetrics(meterProvider)
	if err != nil {
		return nil, err
	}

	return []grpc.ServerOption{
		grpc.StatsHandler(otelgrpc.NewServerHandler(
			otelgrpc.WithTracerProvider(tracerProvider),
			otelgrpc.WithMeterProvider(noop.NewMeterProvider()),
			otelgrpc.WithPropagators(otel.GetTextMapPropagator()),
		)),
		grpc.ChainUnaryInterceptor(
			Tracing(),
			Logging(logger),
			metrics.unary,
			Recover(logger),
		),
		grpc.ChainStreamInterceptor(
			StreamTracing(),
			StreamLogging(logger),
			metrics.stream,
			StreamRecover(logger),
		),
	}, nil
}
