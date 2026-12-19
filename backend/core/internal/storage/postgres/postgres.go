// Package postgres implements the seller and bot storage contract using PostgreSQL.
package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
	"github.com/T1mC0de/bot_constructor/backend/core/internal/storage"
	_ "github.com/lib/pq"
)

type Store struct {
	db *sql.DB
}

var _ storage.Store = (*Store)(nil)

func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL connection configuration")
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(time.Minute)

	var ready bool
	err = db.QueryRowContext(ctx, `
		SELECT to_regclass('surveys') IS NOT NULL
		   AND to_regclass('orders') IS NOT NULL
		   AND to_regclass('order_answers') IS NOT NULL
           AND EXISTS (SELECT 1 FROM pg_attribute
                       WHERE attrelid = to_regclass('orders') AND attname = 'status'
                         AND NOT attisdropped)
	`).Scan(&ready)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("check PostgreSQL connection and schema: %w", err)
	}
	if !ready {
		db.Close()
		return nil, errors.New("PostgreSQL Store schema is missing; apply the core migrations")
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) GetSurvey(ctx context.Context) (model.Survey, error) {
	var document []byte
	err := s.db.QueryRowContext(ctx, "SELECT document FROM surveys WHERE id = 1").Scan(&document)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Survey{}, storage.ErrNoSurvey
	}
	if err != nil {
		return model.Survey{}, fmt.Errorf("read survey: %w", err)
	}
	var survey model.Survey
	if err := json.Unmarshal(document, &survey); err != nil {
		return model.Survey{}, fmt.Errorf("decode stored survey: %w", err)
	}
	return survey, nil
}

func (s *Store) SaveSurvey(ctx context.Context, survey model.Survey) error {
	return saveSurvey(ctx, s.db, survey)
}

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func saveSurvey(ctx context.Context, executor sqlExecutor, survey model.Survey) error {
	document, err := json.Marshal(survey)
	if err != nil {
		return fmt.Errorf("encode survey: %w", err)
	}
	_, err = executor.ExecContext(ctx, `
		INSERT INTO surveys (id, document) VALUES (1, $1)
		ON CONFLICT (id) DO UPDATE SET document = EXCLUDED.document
	`, string(document))
	if err != nil {
		return fmt.Errorf("save survey: %w", err)
	}
	return nil
}

func (s *Store) CreateOrder(ctx context.Context, order model.Order) (model.Order, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Order{}, fmt.Errorf("begin order transaction: %w", err)
	}
	defer tx.Rollback()

	username, _ := json.Marshal(order.Username)
	err = tx.QueryRowContext(ctx, `
		INSERT INTO orders (telegram_user_id, username, has_answers) VALUES ($1, $2, $3)
		RETURNING id, received_at
	`, order.TelegramUserID, string(username), order.Answers != nil).Scan(&order.ID, &order.ReceivedAt)
	if err != nil {
		return model.Order{}, fmt.Errorf("insert order: %w", err)
	}
	if err := insertAnswers(ctx, tx, order); err != nil {
		return model.Order{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Order{}, fmt.Errorf("commit order: %w", err)
	}
	order.ReceivedAt = order.ReceivedAt.UTC()
	order.Status = model.OrderStatusNew
	return order, nil
}

func insertAnswers(ctx context.Context, tx *sql.Tx, order model.Order) error {
	for position, answer := range order.Answers {
		document, err := json.Marshal(answer)
		if err != nil {
			return fmt.Errorf("encode answer %d: %w", position, err)
		}
		_, err = tx.ExecContext(ctx,
			"INSERT INTO order_answers (order_id, position, document) VALUES ($1, $2, $3)",
			order.ID, position, string(document))
		if err != nil {
			return fmt.Errorf("insert answer %d: %w", position, err)
		}
	}
	return nil
}

func (s *Store) ListOrders(ctx context.Context) ([]model.Order, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id, o.received_at, o.telegram_user_id, o.username, o.has_answers, o.status,
		       COALESCE((SELECT json_agg(a.document ORDER BY a.position)
		                 FROM order_answers a WHERE a.order_id = o.id), '[]'::json)
		FROM orders o
		ORDER BY o.received_at, o.id
	`)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	orders := []model.Order{}
	for rows.Next() {
		var order model.Order
		var username, answers []byte
		var hasAnswers bool
		err := rows.Scan(&order.ID, &order.ReceivedAt, &order.TelegramUserID, &username, &hasAnswers, &order.Status, &answers)
		if err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		if err := json.Unmarshal(username, &order.Username); err != nil {
			return nil, fmt.Errorf("decode order username: %w", err)
		}
		if hasAnswers {
			if err := json.Unmarshal(answers, &order.Answers); err != nil {
				return nil, fmt.Errorf("decode order answers: %w", err)
			}
		}
		order.ReceivedAt = order.ReceivedAt.UTC()
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read order rows: %w", err)
	}
	return orders, nil
}

func (s *Store) UpdateOrderStatus(ctx context.Context, id int64, status string) error {
	result, err := s.db.ExecContext(ctx, "UPDATE orders SET status = $2 WHERE id = $1", id, status)
	if err != nil {
		return fmt.Errorf("update order status: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check updated order status: %w", err)
	}
	if count == 0 {
		return storage.ErrOrderNotFound
	}
	return nil
}

// DB exposes the connection pool to the owner-scoped cabinet repository.
func (s *Store) DB() *sql.DB { return s.db }
