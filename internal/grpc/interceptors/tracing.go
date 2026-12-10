package interceptors

import (
	"context"

	otelcodes "go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Tracing() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		response, err := handler(ctx, req)
		recordServerError(ctx, status.Code(err), err)
		return response, err
	}
}

func StreamTracing() grpc.StreamServerInterceptor {
	return func(service any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		err := handler(service, stream)
		recordServerError(stream.Context(), streamStatusCode(err), err)
		return err
	}
}

func recordServerError(ctx context.Context, code codes.Code, err error) {
	if !isServerError(code) {
		return
	}

	span := trace.SpanFromContext(ctx)
	span.RecordError(err)
	span.SetStatus(otelcodes.Error, code.String())
	span.SetAttributes(semconv.ErrorTypeKey.String(code.String()))
}

func streamStatusCode(err error) codes.Code {
	if rpcStatus, ok := status.FromError(err); ok {
		return rpcStatus.Code()
	}
	return status.FromContextError(err).Code()
}

func isServerError(code codes.Code) bool {
	switch code {
	case codes.Unknown, codes.DeadlineExceeded, codes.Unimplemented, codes.Internal, codes.Unavailable, codes.DataLoss:
		return true
	default:
		return false
	}
}
