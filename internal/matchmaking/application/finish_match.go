package application

import (
	"context"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

type MatchFinisher interface {
	FinishMatch(ctx context.Context, id matchmaking.MatchID, result matchmaking.Result, now time.Time) error
}

type FinishMatchHandler struct {
	finisher MatchFinisher
	now      func() time.Time
}

func NewFinishMatchHandler(finisher MatchFinisher, now func() time.Time) *FinishMatchHandler {
	return &FinishMatchHandler{finisher: finisher, now: now}
}

func (h *FinishMatchHandler) Handle(ctx context.Context, id string, values map[string]any) error {
	matchID, err := matchmaking.NewMatchID(id)
	if err != nil {
		return err
	}
	result, err := matchmaking.NewResult(values)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), databaseTimeout)
	defer cancel()
	if err := h.finisher.FinishMatch(ctx, matchID, result, h.now()); err != nil {
		return fmt.Errorf("finish match: %w", err)
	}
	return nil
}
