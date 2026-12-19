package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
)

// Import replaces an empty store with a snapshot from the old JSON store.
// The lock also serializes concurrent imports and normal writers.
func (s *Store) Import(ctx context.Context, survey *model.Survey, orders []model.Order) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin JSON import: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, "LOCK TABLE surveys, orders IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return fmt.Errorf("lock PostgreSQL Store for import: %w", err)
	}
	var occupied bool
	err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM surveys) OR EXISTS(SELECT 1 FROM orders)").Scan(&occupied)
	if err != nil {
		return fmt.Errorf("check import destination: %w", err)
	}
	if occupied {
		return errors.New("JSON import requires an empty PostgreSQL Store")
	}
	if survey != nil {
		if err := saveSurvey(ctx, tx, *survey); err != nil {
			return err
		}
	}
	var maxID int64
	for _, order := range orders {
		if order.ID <= 0 || order.ID == math.MaxInt64 {
			return fmt.Errorf("cannot import order with ID %d", order.ID)
		}
		status := order.Status
		if status == "" {
			status = model.OrderStatusNew
		}
		username, _ := json.Marshal(order.Username)
		_, err := tx.ExecContext(ctx, `
			INSERT INTO orders (id, received_at, telegram_user_id, username, has_answers, status)
			OVERRIDING SYSTEM VALUE VALUES ($1, $2, $3, $4, $5, $6)
		`, order.ID, order.ReceivedAt, order.TelegramUserID, string(username), order.Answers != nil, status)
		if err != nil {
			return fmt.Errorf("import order %d: %w", order.ID, err)
		}
		if err := insertAnswers(ctx, tx, order); err != nil {
			return fmt.Errorf("import order %d: %w", order.ID, err)
		}
		maxID = max(maxID, order.ID)
	}
	if maxID > 0 {
		// RESTART is transactional. The only interpolated value is an int64.
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE orders ALTER COLUMN id RESTART WITH %d", maxID+1)); err != nil {
			return fmt.Errorf("restart order identity after import: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit JSON import: %w", err)
	}
	return nil
}
