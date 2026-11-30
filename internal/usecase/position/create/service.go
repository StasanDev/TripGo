package create

type Service struct {
	posRepo         positionRepository
	tripRepo        tripRepository
	txManager       txManager
	pendingRequests pendingRequestCanceller
	metrics         positionRecorder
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
