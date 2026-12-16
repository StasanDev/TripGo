package interceptors

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Logging(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		startedAt := time.Now()
		response, err := handler(ctx, req)

		logResult(ctx, logger, "gRPC request handled", info.FullMethod, status.Code(err), startedAt)

		return response, err
	}
}

func StreamLogging(logger *slog.Logger) grpc.StreamServerInterceptor {
	return func(service any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		startedAt := time.Now()
		err := handler(service, stream)

		logResult(stream.Context(), logger, "gRPC stream handled", info.FullMethod, streamStatusCode(err), startedAt)

		return err
	}
}

func logResult(ctx context.Context, logger *slog.Logger, message, method string, code codes.Code, startedAt time.Time) {
	level := slog.LevelInfo
	if isServerError(code) {
		level = slog.LevelError
	}
	logger.LogAttrs(ctx, level, message,
		slog.String("method", method),
		slog.String("code", code.String()),
		slog.Int64("duration_ms", time.Since(startedAt).Milliseconds()),
	)
}
