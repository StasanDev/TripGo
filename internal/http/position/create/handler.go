package create

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	api "github.com/StasanDev/avitoLabs/internal/generated"
	"github.com/StasanDev/avitoLabs/internal/http/position"
	"github.com/StasanDev/avitoLabs/internal/http/response"
)

type Handler struct {
	creator creator
	logger  *slog.Logger
}

func NewHandler(creator creator, logger *slog.Logger) *Handler {
	return &Handler{
		creator: creator,
		logger:  logger,
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request, id api.TripId) {
	payload, err := io.ReadAll(r.Body)
	if err != nil {
		h.writeInvalidRequest(w, r, err)
		return
	}

	var body api.PositionData
	if err := json.Unmarshal(payload, &body); err != nil {
		h.writeInvalidRequest(w, r, err)
		return
	}
	input := positionInputFromAPI(body)
	pos, err := h.creator.Create(r.Context(), id, input)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	if err := response.WriteJSON(w, http.StatusCreated, position.ToAPI(pos)); err != nil {
		h.logger.ErrorContext(
			r.Context(),
			"failed to write create trip position response",
			slog.Any("error", err),
		)
	}
}

func (h *Handler) writeInvalidRequest(
	w http.ResponseWriter,
	r *http.Request,
	err error,
) {
	if writeErr := response.WriteInvalidRequest(w, r, err); writeErr != nil {
		h.logger.ErrorContext(
			r.Context(),
			"failed to write create trip position invalid request response",
			slog.Any("error", writeErr),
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
			"create trip position failed",
			slog.Any("error", err),
		)
	}

	if writeErr != nil {
		h.logger.ErrorContext(
			r.Context(),
			"failed to write create trip position error response",
			slog.Any("error", writeErr),
		)
	}
}
