package postgres

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
	"github.com/T1mC0de/bot_constructor/backend/core/internal/storage"
)

// Each pool connection uses the same private search_path, including after Open.
func isolatedDSN(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("POSTGRES_STORE_TEST_DSN")
	if raw == "" {
		t.Skip("run dev/postgres-store/check.sh")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Path != "/bot_constructor_test" || u.Hostname() != "127.0.0.1" {
		t.Fatal("expected a disposable local bot_constructor_test database")
	}
	admin, err := sql.Open("postgres", raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	var suffix [10]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("store_%x", suffix)
	if _, err := admin.Exec("CREATE SCHEMA " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + name + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	query := u.Query()
	query.Set("search_path", name)
	u.RawQuery = query.Encode()
	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, file := range []string{"000001_store", "000002_order_status"} {
		data, err := os.ReadFile("../../../migrations/" + file + ".up.sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(string(data)); err != nil {
			t.Fatal(err)
		}
	}
	return u.String()
}

func TestStoreRoundTrip(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dsn := isolatedDSN(t)
	open := func() *Store {
		t.Helper()
		s, err := Open(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	s := open()
	q := model.Question{ID: "color", Text: "Цвет?\nВыберите", Options: []string{"🌷", "白"}}
	survey := model.Survey{Greeting: "Цветы 🌷", Questions: []model.Question{q}}
	if err := s.SaveSurvey(ctx, survey); err != nil {
		t.Fatal(err)
	}
	var want []model.Order
	for i, answers := range [][]model.Answer{{{QuestionID: q.ID, QuestionText: q.Text, Answer: "белый\n白 🌷"}}, nil, {}} {
		o, err := s.CreateOrder(ctx, model.Order{ID: 99, TelegramUserID: 777, Username: "seller", Answers: answers})
		if err != nil || o.ID != int64(i+1) || o.Status != "new" || o.ReceivedAt.Location() != time.UTC || o.ReceivedAt.IsZero() {
			t.Fatalf("create: %+v %v", o, err)
		}
		want = append(want, o)
	}
	// Force a tie, then prove ordering by time takes precedence over ID.
	if _, err := s.db.Exec("UPDATE orders SET received_at='2026-01-02T00:00:00Z'::timestamptz - CASE WHEN id=3 THEN interval '1 day' ELSE interval '0' END"); err != nil {
		t.Fatal(err)
	}
	for i := range want {
		want[i].ReceivedAt = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	}
	want[2].ReceivedAt = want[2].ReceivedAt.Add(-24 * time.Hour)
	if err := s.UpdateOrderStatus(ctx, 300, "done"); !errors.Is(err, storage.ErrOrderNotFound) {
		t.Fatal(err)
	}
	for _, status := range []string{"in_progress", "done"} {
		if err := s.UpdateOrderStatus(ctx, 1, status); err != nil {
			t.Fatal(err)
		}
		want[0].Status = status
	}
	if err := s.UpdateOrderStatus(ctx, 1, "bad"); err == nil {
		t.Fatal("invalid status accepted")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	if got, err := s.GetSurvey(ctx); err != nil || !reflect.DeepEqual(got, survey) {
		t.Fatalf("survey: %+v %v", got, err)
	}
	if got, err := s.ListOrders(ctx); err != nil || !reflect.DeepEqual(got, []model.Order{want[2], want[0], want[1]}) {
		t.Fatalf("orders: %+v %v", got, err)
	}
}
