package container

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/StasanDev/avitoLabs/internal/config"
	"github.com/StasanDev/avitoLabs/internal/consumer/tripcommands"
	tripv1 "github.com/StasanDev/avitoLabs/internal/generated/trip/v1"
	grpctransport "github.com/StasanDev/avitoLabs/internal/grpc"
	"github.com/StasanDev/avitoLabs/internal/grpc/interceptors"
	grpcpositioncreate "github.com/StasanDev/avitoLabs/internal/grpc/position/create"
	grpcpositionget "github.com/StasanDev/avitoLabs/internal/grpc/position/get"
	grpcpositionwatch "github.com/StasanDev/avitoLabs/internal/grpc/position/watch"
	grpccreate "github.com/StasanDev/avitoLabs/internal/grpc/trip/create"
	grpcfinish "github.com/StasanDev/avitoLabs/internal/grpc/trip/finish"
	grpcget "github.com/StasanDev/avitoLabs/internal/grpc/trip/get"
	httptransport "github.com/StasanDev/avitoLabs/internal/http"
	positioncreatehandler "github.com/StasanDev/avitoLabs/internal/http/position/create"
	positiongethandler "github.com/StasanDev/avitoLabs/internal/http/position/get"
	tripcreatehandler "github.com/StasanDev/avitoLabs/internal/http/trip/create"
	tripfinishhandler "github.com/StasanDev/avitoLabs/internal/http/trip/finish"
	tripgethandler "github.com/StasanDev/avitoLabs/internal/http/trip/get"
	"github.com/StasanDev/avitoLabs/internal/infra/kafka"
	"github.com/StasanDev/avitoLabs/internal/infra/positionstream"
	database "github.com/StasanDev/avitoLabs/internal/infra/postgres/pool"
	"github.com/StasanDev/avitoLabs/internal/infra/postgres/transaction/txmanager"
	"github.com/StasanDev/avitoLabs/internal/infra/telemetry"
	"github.com/StasanDev/avitoLabs/internal/producer/events/trip"
	commandrepo "github.com/StasanDev/avitoLabs/internal/repository/postgres/command"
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
	httpServer         *http.Server
	grpcServer         *grpc.Server
	grpcListener       net.Listener
	telemetryProviders *telemetry.Providers
	workerPool         *positions.Pool
	scannerTicker      *time.Ticker
	closePush          func() error
	kafkaProducer      *kafka.Producer
	stopTripCommands   func(context.Context) error
	positionStreams    *positionstream.Hub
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
	messagingMetrics, err := telemetry.NewMessagingMetrics(providers.Meter)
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

	var brokers []string
	for address := range strings.SplitSeq(cfg.Broker.BrokerBrokers, ",") {
		address = strings.TrimSpace(address)
		if address != "" {
			brokers = append(brokers, address)
		}
	}
	kafkaProducer, err := kafka.NewProducerClient(brokers, providers.Meter, providers.Tracer, messagingMetrics)
	if err != nil {
		pool.Close()
		return nil, errors.Join(err, shutdownTelemetryProviders(providers, cfg.ShutdownTimeout))
	}
	tripPublisher := tripevents.NewPublisher(kafkaProducer, cfg.Broker.TripEventsTopic, messagingMetrics)

	tripRepository := triprepo.NewTripRepository(pool, cfg.DB.QueryTimeout, cfg.Position.StaleAfter)
	tripStatusHistoryRepository := triprepo.NewTripStatusRepository(pool, cfg.DB.QueryTimeout)
	idempotencyRepository := triprepo.NewIdempotencyRepository(pool, cfg.DB.QueryTimeout)
	txManager := txmanager.NewTxManager(pool, cfg.DB.QueryTimeout)
	positionRepository := posrepo.NewPositionRepository(pool, cfg.DB.QueryTimeout)
	pushClient, closePush, err := newPushClient(cfg.Push, providers)
	if err != nil {
		kafkaProducer.Close()
		pool.Close()
		return nil, errors.Join(fmt.Errorf("create Push client: %w", err), shutdownTelemetryProviders(providers, cfg.ShutdownTimeout))
	}
	cleanup := func() error {
		closeErr := closePush()
		kafkaProducer.Close()
		pool.Close()
		return errors.Join(closeErr, shutdownTelemetryProviders(providers, cfg.ShutdownTimeout))
	}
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
		return nil, errors.Join(err, cleanup())
	}

	createTripService := createtripusecase.NewService(
		tripRepository, txManager, idempotencyRepository,
		tripStatusHistoryRepository, cfg.IdempotencyTTL,
		providers,
	)
	getService := gettripusecase.NewService(tripRepository)
	positionStreams := positionstream.NewHub()
	finishService := finishtripusecase.NewService(
		tripRepository, tripStatusHistoryRepository, txManager,
		tripCompletionRecorder{streams: positionStreams, telemetry: providers}, tripPublisher, logger,
	)

	getListPositionService := positiongetusecase.NewService(positionRepository, tripRepository)
	createPositionService := positioncreateusecase.NewService(
		positionRepository, tripRepository, txManager, workerPool, positionMetrics,
	).WithPublisher(positionStreams)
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
		return nil, errors.Join(fmt.Errorf("build HTTP router: %w", err), cleanup())
	}

	httpServer := &http.Server{
		Addr:              cfg.Http.Addr,
		Handler:           router,
		ReadTimeout:       cfg.Http.ReadTimeout,
		ReadHeaderTimeout: cfg.Http.ReadHeaderTimeout,
		WriteTimeout:      cfg.Http.WriteTimeout,
		IdleTimeout:       cfg.Http.IdleTimeout,
	}

	grpcOptions, err := interceptors.ServerOptions(logger, providers.Tracer, providers.Meter)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("build gRPC interceptors: %w", err), cleanup())
	}
	grpcServer := grpc.NewServer(grpcOptions...)
	tripv1.RegisterTripServiceServer(
		grpcServer,
		grpctransport.NewServer(
			grpccreate.NewHandler(createTripService, logger),
			grpcget.NewHandler(getService, logger),
			grpcfinish.NewHandler(finishService, logger),
			grpcpositioncreate.NewHandler(createPositionService, logger),
			grpcpositionget.NewHandler(getListPositionService, logger),
			grpcpositionwatch.NewHandler(getService, positionStreams, logger),
		),
	)
	grpcHealth := health.NewServer()
	grpcHealth.SetServingStatus(tripv1.TripService_ServiceDesc.ServiceName, healthv1.HealthCheckResponse_SERVING)
	healthv1.RegisterHealthServer(grpcServer, grpcHealth)
	reflection.Register(grpcServer)

	listener, err := net.Listen("tcp", cfg.Grpc.Addr)
	if err != nil {
		grpcServer.Stop()
		return nil, errors.Join(fmt.Errorf("listen for gRPC on %s: %w", cfg.Grpc.Addr, err), cleanup())
	}
	kafkaConsumer, err := kafka.NewConsumerClient(
		brokers, cfg.Broker.TripCommandsTopic, cfg.Broker.ConsumerGroup, providers.Meter, providers.Tracer,
	)
	if err != nil {
		return nil, errors.Join(err, listener.Close(), cleanup())
	}
	lagRegistration, err := messagingMetrics.ObserveConsumerLag(kafkaConsumer.ConsumerLag)
	if err != nil {
		kafkaConsumer.Close(ctx)
		return nil, errors.Join(err, listener.Close(), cleanup())
	}
	commandHandler := tripcommands.NewHandler(
		commandrepo.NewRepository(cfg.DB.QueryTimeout), txManager, createTripService.WithoutRecorder(), providers,
	)
	commandConsumer := tripcommands.NewConsumer(kafkaConsumer, commandHandler, cfg.Broker.TripCommandsDLQTopic, logger, messagingMetrics)
	stopTripCommands := startTripCommands(ctx, commandConsumer, kafkaConsumer)

	scannerTicker := time.NewTicker(cfg.Position.CheckInterval)
	workerPool.Start(ctx, scannerTicker.C)

	return &App{
		pool:               pool,
		httpServer:         httpServer,
		grpcServer:         grpcServer,
		grpcListener:       listener,
		telemetryProviders: providers,
		workerPool:         workerPool,
		scannerTicker:      scannerTicker,
		closePush:          closePush,
		kafkaProducer:      kafkaProducer,
		stopTripCommands: func(ctx context.Context) error {
			return errors.Join(stopTripCommands(ctx), lagRegistration.Unregister())
		},
		positionStreams: positionStreams,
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
