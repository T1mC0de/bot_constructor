package postgres

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
	"github.com/T1mC0de/bot_constructor/backend/core/internal/storage"
)

func TestPostgreSQLStore(t *testing.T) {
	dsn := os.Getenv("POSTGRES_STORE_TEST_DSN")
	if dsn == "" {
		t.Skip("run dev/postgres-store/check.sh to start isolated PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if _, err := store.GetSurvey(ctx); !errors.Is(err, storage.ErrNoSurvey) {
		t.Fatalf("GetSurvey on fresh database = %v, want ErrNoSurvey", err)
	}
	if orders, err := store.ListOrders(ctx); err != nil || orders == nil || len(orders) != 0 {
		t.Fatalf("fresh orders = %v, %v, want an empty array", orders, err)
	}

	survey := model.Survey{Greeting: "Здравствуйте!", Questions: []model.Question{{ID: "item", Text: "Что заказать?"}}}
	legacy := model.Order{
		ID:             7,
		ReceivedAt:     time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC),
		TelegramUserID: 8,
		Username:       "buyer",
		Answers:        []model.Answer{{QuestionID: "item", QuestionText: "Старый вопрос?", Answer: "торт"}},
	}
	if err := store.Import(ctx, &survey, []model.Order{legacy, legacy}); err == nil {
		t.Fatal("duplicate ID unexpectedly imported")
	}
	if _, err := store.GetSurvey(ctx); !errors.Is(err, storage.ErrNoSurvey) {
		t.Fatalf("failed import left a survey behind: %v", err)
	}
	invalid := legacy
	invalid.Status = "unknown"
	if err := store.Import(ctx, &survey, []model.Order{invalid}); err == nil {
		t.Fatal("unknown status accepted")
	}
	legacy.Status = model.OrderStatusDone
	if err := store.Import(ctx, &survey, []model.Order{legacy}); err != nil {
		t.Fatal(err)
	}
	if err := store.Import(ctx, nil, nil); err == nil {
		t.Fatal("second import unexpectedly accepted")
	}

	survey.Greeting = "Новая анкета"
	if err := store.SaveSurvey(ctx, survey); err != nil {
		t.Fatal(err)
	}
	answer := []model.Answer{
		{QuestionID: "item", QuestionText: "Что заказать?", Answer: "хлеб"},
		{QuestionID: "count", QuestionText: "Сколько?", Answer: "2"},
	}
	now, err := store.CreateOrder(ctx, model.Order{ID: 99, TelegramUserID: 9, Username: "new", Answers: answer})
	if err != nil || now.ID != 8 || now.ReceivedAt.IsZero() {
		t.Fatalf("CreateOrder = %+v, %v; want generated ID 8 and timestamp", now, err)
	}

	// Reject the second answer after the parent and first answer were written.
	_, err = store.db.ExecContext(ctx, "ALTER TABLE order_answers ADD CHECK (position < 1) NOT VALID")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateOrder(ctx, model.Order{Answers: answer}); err == nil {
		t.Fatal("expected second answer to fail")
	}
	var count int
	if err := store.db.QueryRowContext(ctx, "SELECT count(*) FROM order_answers").Scan(&count); err != nil || count != 3 {
		t.Fatalf("answer count after rollback = %d, %v; want 3", count, err)
	}

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if actual, err := reopened.GetSurvey(ctx); err != nil || !reflect.DeepEqual(actual, survey) {
		t.Fatalf("survey after reopening = %+v, %v; want %+v", actual, err, survey)
	}

	if actual, err := reopened.ListOrders(ctx); err != nil || !reflect.DeepEqual(actual, []model.Order{legacy, now}) {
		t.Fatalf("orders after reopening = %+v, %v; want original and new order", actual, err)
	}
}
