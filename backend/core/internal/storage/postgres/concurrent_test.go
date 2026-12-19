package postgres

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
)

func TestCommittedOrdersSurviveWriterFailures(t *testing.T) {
	raw := os.Getenv("POSTGRES_FAULT_TEST_DSN")
	if raw == "" {
		t.Skip("run dev/postgres-store/check.sh")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/store_fault_test" {
		t.Fatal("requires disposable store_fault_test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := Open(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Fail on the second answer, after the parent and first child are written.
	// The backend to terminate is always this transaction's own connection.
	_, err = s.db.ExecContext(ctx, `
 CREATE FUNCTION fail_test_write() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
   IF NEW.position = 1 THEN
     CASE NEW.document->>'answer'
       WHEN 'abort' THEN RAISE EXCEPTION 'injected rollback';
       WHEN 'disconnect' THEN PERFORM pg_terminate_backend(pg_backend_pid());
       ELSE NULL;
     END CASE;
   END IF;
   RETURN NEW;
 END; $$;
 CREATE TRIGGER fault BEFORE INSERT ON order_answers FOR EACH ROW EXECUTE FUNCTION fail_test_write();`)
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		index int
		order model.Order
		err   error
	}
	const writers = 32
	ready := make(chan struct{})
	results := make(chan result, writers+2)
	write := func(index int, answer string) result {
		o, e := s.CreateOrder(ctx, model.Order{TelegramUserID: int64(index + 1), Answers: []model.Answer{
			{QuestionID: "a", QuestionText: "Имя?", Answer: fmt.Sprint(index)},
			{QuestionID: "b", QuestionText: "Цвет?", Answer: answer},
		}})
		return result{index, o, e}
	}
	for i := 0; i < writers+2; i++ {
		go func(index int) {
			<-ready
			answer := "белый"
			switch index {
			case writers:
				answer = "abort"
			case writers + 1:
				answer = "disconnect"
			}
			results <- write(index, answer)
		}(i)
	}
	close(ready)
	want := map[int64]model.Order{}
	record := func(r result) {
		if r.err != nil || r.order.ID <= 0 {
			t.Errorf("writer %d: %v", r.index, r.err)
			return
		}
		if _, exists := want[r.order.ID]; exists {
			t.Errorf("duplicate id %d", r.order.ID)
		}
		want[r.order.ID] = r.order
	}
	for i := 0; i < writers+2; i++ {
		r := <-results
		if r.index >= writers {
			if r.err == nil || r.order.ID != 0 || !strings.Contains(r.err.Error(), "insert answer 1:") {
				t.Errorf("failure at unexpected stage %d: %v", r.index, r.err)
			}
			continue
		}
		record(r)
	}
	record(write(writers+2, "after"))
	reader, err := Open(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	got, err := reader.ListOrders(ctx)
	if err != nil || len(want) != writers+1 || len(got) != len(want) {
		t.Fatalf("persisted=%d committed=%d err=%v", len(got), len(want), err)
	}
	for _, o := range got {
		if !reflect.DeepEqual(o, want[o.ID]) {
			t.Fatalf("missing, partial or mixed order: %+v", o)
		}
		delete(want, o.ID)
	}
	if len(want) != 0 {
		t.Fatal("missing committed orders")
	}
	var total int
	if err := reader.db.QueryRowContext(ctx, "SELECT count(*) FROM order_answers").Scan(&total); err != nil || total != 2*(writers+1) {
		t.Fatalf("answer count=%d err=%v", total, err)
	}
}
