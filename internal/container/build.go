package container

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/StasanDev/avitoLabs/internal/config"
	"github.com/StasanDev/avitoLabs/internal/gateway/push"
	httptransport "github.com/StasanDev/avitoLabs/internal/http"
	positioncreatehandler "github.com/StasanDev/avitoLabs/internal/http/position/create"
	positiongethandler "github.com/StasanDev/avitoLabs/internal/http/position/get"
	tripcreatehandler "github.com/StasanDev/avitoLabs/internal/http/trip/create"
	tripfinishhandler "github.com/StasanDev/avitoLabs/internal/http/trip/finish"
	tripgethandler "github.com/StasanDev/avitoLabs/internal/http/trip/get"
	database "github.com/StasanDev/avitoLabs/internal/infra/postgres/pool"
	"github.com/StasanDev/avitoLabs/internal/infra/postgres/transaction/txmanager"
	"github.com/StasanDev/avitoLabs/internal/infra/telemetry"
	posrepo "github.com/StasanDev/avitoLabs/internal/repository/postgres/position"
	triprepo "github.com/StasanDev/avitoLabs/internal/repository/postgres/trip"
	positioncreateusecase "github.com/StasanDev/avitoLabs/internal/usecase/position/create"
	positiongetusecase "github.com/StasanDev/avitoLabs/internal/usecase/position/get"
	createtripusecase "github.com/StasanDev/avitoLabs/internal/usecase/trip/create"
	finishtripusecase "github.com/StasanDev/avitoLabs/internal/usecase/trip/finish"
	gettripusecase "github.com/StasanDev/avitoLabs/internal/usecase/trip/get"
	"github.com/StasanDev/avitoLabs/internal/worker/positions"
)

type App struct {
	pool               *pgxpool.Pool
	server             *http.Server
	telemetryProviders *telemetry.Providers
	workerPool         *positions.Pool
	scannerTicker      *time.Ticker
	pushClient         *push.Client
}

func BuildApp(
	ctx context.Context,
	cfg *config.Config,
	logger *slog.Logger,
	serviceVersion string,
) (*App, error) {
	providers, err := telemetry.NewProviders(
		ctx,
		cfg.OTel.ServiceName,
		serviceVersion,
		cfg.ShutdownTimeout,
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("create telemetry providers: %w", err)
	}
	positionMetrics, err := telemetry.NewPositionMetrics(providers.Meter)
	if err != nil {
		return nil, errors.Join(err, shutdownTelemetryProviders(providers, cfg.ShutdownTimeout))
	}

	dbCtx, cancel := context.WithTimeout(ctx, cfg.DB.ConnectTimeout)
	defer cancel()
	pool, err := database.NewPostgresPool(
		dbCtx,
		&cfg.DB,
		providers.Tracer,
		providers.Meter,
	)
	if err != nil {
		return nil, errors.Join(
			fmt.Errorf("failed to create postgres pool: %w", err),
			shutdownTelemetryProviders(providers, cfg.ShutdownTimeout),
		)
	}
	logger.Info("connected to db")

	tripRepository := triprepo.NewTripRepository(pool, cfg.DB.QueryTimeout, cfg.Position.StaleAfter)
	tripStatusHistoryRepository := triprepo.NewTripStatusRepository(pool, cfg.DB.QueryTimeout)
	idempotencyRepository := triprepo.NewIdempotencyRepository(pool, cfg.DB.QueryTimeout)
	txManager := txmanager.NewTxManager(pool, cfg.DB.QueryTimeout)
	positionRepository := posrepo.NewPositionRepository(pool, cfg.DB.QueryTimeout)
	pushClient := push.NewClient(cfg.Push.HttpUrl, cfg.Push.RequestTimeout, providers.Tracer)
	workerPool := positions.NewPool(
		logger,
		cfg.Position.Workers,
		cfg.Position.QueueSize,
		cfg.Position.ScanBatchSize,
		tripRepository,
		pushClient,
		positionMetrics,
		providers.Tracer.Tracer("tripgo.positions"),
	)
	if err := positionMetrics.ObservePool(workerPool.QueueSize, workerPool.ActiveWorkers); err != nil {
		pool.Close()
		return nil, errors.Join(err, shutdownTelemetryProviders(providers, cfg.ShutdownTimeout))
	}

	createTripService := createtripusecase.NewService(
		tripRepository, txManager, idempotencyRepository,
		tripStatusHistoryRepository, cfg.IdempotencyTTL,
		providers,
	)
	getService := gettripusecase.NewService(tripRepository)
	finishService := finishtripusecase.NewService(tripRepository, tripStatusHistoryRepository, txManager, providers)

	getListPositionService := positiongetusecase.NewService(positionRepository, tripRepository)
	createPositionService := positioncreateusecase.NewService(
		positionRepository, tripRepository, txManager, workerPool, positionMetrics,
	)
	httpHandler := httptransport.NewHandler(
		tripcreatehandler.NewHandler(createTripService, logger),
		tripgethandler.NewHandler(getService, logger),
		tripfinishhandler.NewHandler(finishService, logger),
		positioncreatehandler.NewHandler(createPositionService, logger),
		positiongethandler.NewHandler(getListPositionService, logger),
		pool,
		cfg.DB.QueryTimeout,
		logger,
	)
	router, err := httptransport.NewRouter(
		httpHandler,
		logger,
		providers.Tracer,
		providers.Meter,
	)
	if err != nil {
		pool.Close()
		return nil, errors.Join(
			fmt.Errorf("build HTTP router: %w", err),
			shutdownTelemetryProviders(providers, cfg.ShutdownTimeout),
		)
	}

	scannerTicker := time.NewTicker(cfg.Position.CheckInterval)
	workerPool.Start(ctx, scannerTicker.C)

	server := &http.Server{
		Addr:              cfg.Http.Addr,
		Handler:           router,
		ReadTimeout:       cfg.Http.ReadTimeout,
		ReadHeaderTimeout: cfg.Http.ReadHeaderTimeout,
		WriteTimeout:      cfg.Http.WriteTimeout,
		IdleTimeout:       cfg.Http.IdleTimeout,
	}

	return &App{
		pool:               pool,
		server:             server,
		telemetryProviders: providers,
		workerPool:         workerPool,
		scannerTicker:      scannerTicker,
		pushClient:         pushClient,
	}, nil
}

func shutdownTelemetryProviders(providers *telemetry.Providers, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if err := providers.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown telemetry: %w", err)
	}

	return nil
}
