// Package storage describes how core keeps the survey and the orders.
// The API uses the Store interface. PostgreSQL backs the running core, and
// the JSON file adapter reads snapshots for import and existing tests.
package storage

import (
	"context"
	"errors"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
)

// ErrNoSurvey means the seller has not uploaded a survey yet.
var ErrNoSurvey = errors.New("survey is not uploaded yet")
var ErrOrderNotFound = errors.New("order not found")

type Store interface {
	// GetSurvey returns the current survey or ErrNoSurvey.
	GetSurvey(ctx context.Context) (model.Survey, error)
	// SaveSurvey replaces the current survey. The caller validates it first.
	SaveSurvey(ctx context.Context, survey model.Survey) error
	// CreateOrder assigns the order its number and the time it was received, and saves it.
	CreateOrder(ctx context.Context, order model.Order) (model.Order, error)
	// ListOrders returns all orders, oldest first.
	ListOrders(ctx context.Context) ([]model.Order, error)
	UpdateOrderStatus(ctx context.Context, id int64, status string) error
}
