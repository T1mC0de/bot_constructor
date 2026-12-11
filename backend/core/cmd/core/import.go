package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/storage"
	"github.com/T1mC0de/bot_constructor/backend/core/internal/storage/jsonfile"
	"github.com/T1mC0de/bot_constructor/backend/core/internal/storage/postgres"
)

func importJSON(ctx context.Context, destination *postgres.Store) error {
	source := jsonfile.New(getenv("SURVEY_FILE", "data/survey.json"), getenv("ORDERS_FILE", "data/orders.json"))
	survey, err := source.GetSurvey(ctx)
	if err != nil && !errors.Is(err, storage.ErrNoSurvey) {
		return fmt.Errorf("read JSON survey: %w", err)
	}
	hasSurvey := err == nil
	orders, err := source.ListOrders(ctx)
	if err != nil {
		return fmt.Errorf("read JSON orders: %w", err)
	}
	if !hasSurvey && len(orders) == 0 {
		return errors.New("no JSON survey or orders found to import")
	}
	if hasSurvey {
		err = destination.Import(ctx, &survey, orders)
	} else {
		err = destination.Import(ctx, nil, orders)
	}
	if err != nil {
		return err
	}
	slog.Info("JSON import complete", "survey", hasSurvey, "orders", len(orders))
	return nil
}
