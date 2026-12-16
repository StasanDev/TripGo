package finish

import "log/slog"

type Service struct {
	tripRepository              tripRepository
	tripStatusHistoryRepository tripStatusHistoryRepository
	txManager                   txManager
	recorder                    recorder
	producer                    producer
	logger                      *slog.Logger
}

func NewService(
	tripRepository tripRepository,
	tripStatusHistoryRepository tripStatusHistoryRepository,
	txManager txManager,
	recorder recorder,
	producer producer,
	logger *slog.Logger,
) *Service {
	return &Service{
		tripRepository:              tripRepository,
		tripStatusHistoryRepository: tripStatusHistoryRepository,
		txManager:                   txManager,
		recorder:                    recorder,
		producer:                    producer,
		logger:                      logger,
	}
}
