package create

type Service struct {
	posRepo   positionRepository
	tripRepo  tripRepository
	txManager txManager
}

func NewService(
	posRepo positionRepository,
	tripRepo tripRepository,
	txManager txManager,
) *Service {
	return &Service{
		posRepo:   posRepo,
		tripRepo:  tripRepo,
		txManager: txManager,
	}
}
