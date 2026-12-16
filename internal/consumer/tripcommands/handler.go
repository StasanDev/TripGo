package tripcommands

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

type Result struct {
	TripID    uuid.UUID
	Duplicate bool
}

type Handler struct {
	commands  commandRepository
	txManager txManager
	trips     tripCreator
	recorder  tripRecorder
}

func NewHandler(commands commandRepository, txManager txManager, trips tripCreator, recorder tripRecorder) *Handler {
	return &Handler{
		commands:  commands,
		txManager: txManager,
		trips:     trips,
		recorder:  recorder,
	}
}

func (h *Handler) Handle(ctx context.Context, payload []byte) (Result, error) {
	commandID, input, err := decodeCommand(payload)
	if err != nil {
		return Result{}, err
	}

	var result Result
	if err := h.txManager.Do(ctx, func(txCtx context.Context) error {
		tripID, found, err := h.commands.LockAndFindTrip(txCtx, commandID)
		if err != nil {
			return err
		}
		if found {
			result = Result{TripID: tripID, Duplicate: true}
			return nil
		}

		created, _, err := h.trips.CreateTrip(txCtx, input)
		if err != nil {
			return err
		}
		if err := h.commands.Reserve(txCtx, commandID, created.ID); err != nil {
			return err
		}
		result = Result{TripID: created.ID}
		return nil
	}); err != nil {
		return Result{}, fmt.Errorf("handle CreateTripCommand %s: %w", commandID, err)
	}
	if !result.Duplicate {
		h.recorder.Create(ctx, result.TripID)
	}
	return result, nil
}
