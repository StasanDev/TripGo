package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	api "github.com/StasanDev/avitoLabs/internal/generated"
	positioncreate "github.com/StasanDev/avitoLabs/internal/http/position/create"
	positionget "github.com/StasanDev/avitoLabs/internal/http/position/get"
	"github.com/StasanDev/avitoLabs/internal/http/response"
	tripcreate "github.com/StasanDev/avitoLabs/internal/http/trip/create"
	tripfinish "github.com/StasanDev/avitoLabs/internal/http/trip/finish"
	tripget "github.com/StasanDev/avitoLabs/internal/http/trip/get"
)

type Handler struct {
	tripCreate     *tripcreate.Handler
	tripGet        *tripget.Handler
	tripFinish     *tripfinish.Handler
	positionCreate *positioncreate.Handler
	positionGet    *positionget.Handler

	pinger           pinger
	readinessTimeout time.Duration
	logger           *slog.Logger
}

func NewHandler(
	tripCreateHandler *tripcreate.Handler,
	tripGetHandler *tripget.Handler,
	tripFinishHandler *tripfinish.Handler,
	positionCreateHandler *positioncreate.Handler,
	positionGetHandler *positionget.Handler,
	pinger pinger,
	readinessTimeout time.Duration,
	logger *slog.Logger,
) *Handler {
	return &Handler{
		tripCreate:       tripCreateHandler,
		tripGet:          tripGetHandler,
		tripFinish:       tripFinishHandler,
		positionCreate:   positionCreateHandler,
		positionGet:      positionGetHandler,
		pinger:           pinger,
		readinessTimeout: readinessTimeout,
		logger:           logger,
	}
}

func (h *Handler) CreateTrip(w http.ResponseWriter, r *http.Request, params api.CreateTripParams) {
	h.tripCreate.CreateTrip(w, r, params)
}

func (h *Handler) GetTrip(w http.ResponseWriter, r *http.Request, id api.TripId) {
	h.tripGet.GetTrip(w, r, id)
}

func (h *Handler) FinishTrip(w http.ResponseWriter, r *http.Request, id api.TripId) {
	h.tripFinish.FinishTrip(w, r, id)
}

func (h *Handler) CreateTripPosition(w http.ResponseWriter, r *http.Request, id api.TripId) {
	h.positionCreate.Create(w, r, id)
}

func (h *Handler) ListTripPositions(w http.ResponseWriter, r *http.Request, id api.TripId) {
	h.positionGet.Get(w, r, id)
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	if err := response.WriteJSON(w, http.StatusOK, api.HealthResponse{Status: api.Ok}); err != nil {
		h.logger.ErrorContext(
			r.Context(),
			"failed to write health response",
			slog.Any("error", err),
		)
	}
}

func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.readinessTimeout)
	defer cancel()

	if err := h.pinger.Ping(ctx); err != nil {
		h.logger.ErrorContext(
			r.Context(),
			"readiness check failed",
			slog.Any("error", err),
		)
		if err := response.WriteJSON(
			w,
			http.StatusServiceUnavailable,
			api.HealthResponse{Status: api.Unavailable},
		); err != nil {
			h.logger.ErrorContext(
				r.Context(),
				"failed to write readiness response",
				slog.Any("error", err),
			)
		}
		return
	}

	if err := response.WriteJSON(w, http.StatusOK, api.HealthResponse{Status: api.Ok}); err != nil {
		h.logger.ErrorContext(
			r.Context(),
			"failed to write readiness response",
			slog.Any("error", err),
		)
	}
}
