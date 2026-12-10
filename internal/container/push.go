package container

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/StasanDev/avitoLabs/internal/config"
	pushgrpc "github.com/StasanDev/avitoLabs/internal/gateway/push/grpc"
	pushhttp "github.com/StasanDev/avitoLabs/internal/gateway/push/http"
	"github.com/StasanDev/avitoLabs/internal/infra/telemetry"
)

type positionRequester interface {
	RequestPosition(ctx context.Context, tripID, driverID uuid.UUID) error
}

func newPushClient(cfg config.PushConfig, providers *telemetry.Providers) (positionRequester, func() error, error) {
	switch cfg.Transport {
	case config.PushTransportGRPC:
		client, err := pushgrpc.NewPushGRPCClient(
			cfg.GrpcAddr, cfg.RequestTimeout, providers.Meter.Meter("tripgo.push"), providers.Tracer,
		)
		if err != nil {
			return nil, nil, err
		}
		return client, client.Close, nil
	case config.PushTransportHTTP:
		client := pushhttp.NewClient(cfg.HttpUrl, cfg.RequestTimeout, providers.Tracer)
		return client, func() error {
			client.CloseIdleConnections()
			return nil
		}, nil
	default:
		return nil, nil, fmt.Errorf("unsupported Push transport: %q", cfg.Transport)
	}
}
