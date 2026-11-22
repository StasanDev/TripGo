package get

import (
	"log/slog"
	"net/http"

	api "github.com/StasanDev/avitoLabs/internal/generated"
	"github.com/StasanDev/avitoLabs/internal/http/response"
)

type Handler struct {
	getter getter
	logger *slog.Logger
}

func NewHandler(getter getter, logger *slog.Logger) *Handler {
	return &Handler{
		getter: getter,
		logger: logger,
	}
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request, id api.TripId) {
	list, err := h.getter.Get(r.Context(), id)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	positions := listTripPositionToAPI(list)
	if err := response.WriteJSON(w, http.StatusOK, api.TripPositionsResponse{Positions: positions}); err != nil {
		h.logger.ErrorContext(
			r.Context(),
			"failed to write get list trip position response",
			slog.Any("error", err),
		)
	}
}

func (h *Handler) writeError(
	w http.ResponseWriter,
	r *http.Request,
	err error,
) {
	status, writeErr := response.WriteError(w, r, err)

	if status == http.StatusInternalServerError {
		h.logger.ErrorContext(
			r.Context(),
			"get list trip positions failed",
			slog.Any("error", err),
		)
	}

	if writeErr != nil {
		h.logger.ErrorContext(
			r.Context(),
			"failed to write get list trip position error response",
			slog.Any("error", writeErr),
		)
	}
}
