package container

import (
	"context"
	"errors"
	"fmt"
)

func (a *App) Shutdown(ctx context.Context) error {
	var result error

	if err := a.server.Shutdown(ctx); err != nil {
		result = errors.Join(result, fmt.Errorf("shutdown HTTP server: %w", err))
		if closeErr := a.server.Close(); closeErr != nil {
			result = errors.Join(result, fmt.Errorf("force close HTTP server: %w", closeErr))
		}
	}

	a.scannerTicker.Stop()
	if err := a.workerPool.Shutdown(ctx); err != nil {
		result = errors.Join(result, fmt.Errorf("shutdown worker pool: %w", err))
	}
	a.pushClient.CloseIdleConnections()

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
