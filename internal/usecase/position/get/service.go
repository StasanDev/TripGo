package get

type Service struct {
	positionRepository positionRepository
	tripRepository     tripRepository
}

func NewService(positionRepository positionRepository, tripRepository tripRepository) *Service {
	return &Service{
		positionRepository: positionRepository,
		tripRepository:     tripRepository,
	}
}
