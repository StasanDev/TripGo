package container

import (
	"context"
	"fmt"

	"github.com/StasanDev/avitoLabs/internal/consumer/tripcommands"
	"github.com/StasanDev/avitoLabs/internal/infra/kafka"
)

func startTripCommands(ctx context.Context, consumer *tripcommands.Consumer, client *kafka.Consumer) func(context.Context) error {
	pollCtx, stopPolling := context.WithCancel(ctx)
	workCtx, cancelWork := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer cancelWork()
		consumer.Run(pollCtx, workCtx)
	}()

	return func(shutdownCtx context.Context) error {
		stopPolling()
		defer cancelWork()

		stopCancellation := context.AfterFunc(shutdownCtx, cancelWork)
		defer stopCancellation()

		closed := make(chan struct{})
		go func() {
			defer close(closed)
			<-done
			client.Close(shutdownCtx)
		}()
		select {
		case <-closed:
			return nil
		case <-shutdownCtx.Done():
			return fmt.Errorf("shutdown trip commands consumer: %w", shutdownCtx.Err())
		}
	}
}
