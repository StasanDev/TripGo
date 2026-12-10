package create

type Service struct {
	posRepo         positionRepository
	tripRepo        tripRepository
	txManager       txManager
	pendingRequests pendingRequestCanceller
	metrics         positionRecorder
	publisher       positionPublisher
}

func NewService(
	posRepo positionRepository,
	tripRepo tripRepository,
	txManager txManager,
	pendingRequests pendingRequestCanceller,
	metrics positionRecorder,
) *Service {
	return &Service{
		posRepo:         posRepo,
		tripRepo:        tripRepo,
		txManager:       txManager,
		pendingRequests: pendingRequests,
		metrics:         metrics,
	}
}

func (s Service) WithPublisher(publisher positionPublisher) *Service {
	s.publisher = publisher
	return &s
}
