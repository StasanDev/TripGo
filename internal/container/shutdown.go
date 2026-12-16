package container

import (
	"context"
	"errors"
	"fmt"
)

func (a *App) Shutdown(ctx context.Context) error {
	var result error

	a.positionStreams.Close()
	commandsDone := make(chan error, 1)
	go func() {
		commandsDone <- a.stopTripCommands(ctx)
	}()
	grpcDone := make(chan error, 1)
	go func() {
		grpcDone <- a.shutdownGrpc(ctx)
	}()

	if err := a.httpServer.Shutdown(ctx); err != nil {
		result = errors.Join(result, fmt.Errorf("shutdown HTTP server: %w", err))
		if closeErr := a.httpServer.Close(); closeErr != nil {
			result = errors.Join(result, fmt.Errorf("force close HTTP server: %w", closeErr))
		}
	}

	result = errors.Join(result, <-grpcDone, <-commandsDone)
	a.kafkaProducer.Close()
	a.scannerTicker.Stop()
	if err := a.workerPool.Shutdown(ctx); err != nil {
		result = errors.Join(result, fmt.Errorf("shutdown worker pool: %w", err))
	}
	if err := a.closePush(); err != nil {
		result = errors.Join(result, fmt.Errorf("close Push client: %w", err))
	}

	dbClosed := make(chan struct{})
	go func() {
		a.pool.Close()
		close(dbClosed)
	}()

	select {
	case <-dbClosed:
	case <-ctx.Done():
		result = errors.Join(result, fmt.Errorf("close postgres pool: %w", ctx.Err()))
	}

	if err := a.telemetryProviders.Shutdown(ctx); err != nil {
		result = errors.Join(result, fmt.Errorf("shutdown telemetry: %w", err))
	}
	return result
}

func (a *App) shutdownGrpc(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.grpcServer.GracefulStop()
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		go a.grpcServer.Stop()
		return fmt.Errorf("shutdown gRPC server: %w", ctx.Err())
	}
}
