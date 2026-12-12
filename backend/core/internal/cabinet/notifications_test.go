package cabinet

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
)

func TestNotificationSettingsAndRetries(t *testing.T) {
	s := testServer(t)
	token, owner := login(t, s, "notify@example.test")
	other, _ := login(t, s, "other@example.test")
	b := payload(t, request(t, s, "POST", "/api/v2/bots", token, `{"name":"Notifications"}`), 201)
	id := b["id"].(string)
	path := "/api/v2/bots/" + id
	payload(t, request(t, s, "PATCH", path, token, `{"notify_new_orders":true}`), 409)
	payload(t, request(t, s, "PATCH", path, other, `{"notify_new_orders":true}`), 404)
	if _, err := s.db.Exec("UPDATE cabinet_users SET telegram_id=123 WHERE id=$1", owner); err != nil {
		t.Fatal(err)
	}
	b = payload(t, request(t, s, "PATCH", path, token, `{"notify_new_orders":true}`), 200)
	if b["name"] != "Notifications" || b["notify_new_orders"] != true {
		t.Fatal(b)
	}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("INSERT INTO cabinet_orders(id,bot_id,tg_user_id,username,answers) VALUES('notify-order',$1,789,'buyer','[]')", id); err != nil {
		t.Fatal(err)
	}
	if err = queueOrderNotification(context.Background(), tx, id, "notify-order", telegramUser{ID: 789}, []model.Answer{{QuestionText: "Детали?", Answer: strings.Repeat("🌹", 2500)}}); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	calls := 0
	s.http = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 2 {
			return nil, fmt.Errorf("offline")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":true}`)), Header: make(http.Header)}, nil
	})}
	for i := 0; i < 2; i++ {
		if _, err = s.deliverNotification(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	var part, attempts, count int
	if err = s.db.QueryRow("SELECT next_part,attempts FROM cabinet_notification_outbox WHERE order_id='notify-order'").Scan(&part, &attempts); err != nil || part != 1 || attempts != 1 {
		t.Fatal("progress lost", part, attempts, err)
	}
	if err = s.db.QueryRow("SELECT count(*) FROM cabinet_orders").Scan(&count); err != nil || count != 1 {
		t.Fatal("order lost on notification failure")
	}
	if got, err := s.deliverNotification(context.Background()); err != nil || got {
		t.Fatal("retry ignored backoff", err)
	}
	if _, err = s.db.Exec("UPDATE cabinet_notification_outbox SET next_attempt_at=now()"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.deliverNotification(context.Background()); err != nil {
		t.Fatal(err)
	}
	var done bool
	if err = s.db.QueryRow("SELECT delivered_at IS NOT NULL FROM cabinet_notification_outbox").Scan(&done); err != nil || !done {
		t.Fatal("retry did not finish", err)
	}
	// Disabling also removes pending jobs and remains a partial patch.
	if _, err = s.db.Exec("UPDATE cabinet_notification_outbox SET delivered_at=NULL,next_part=0"); err != nil {
		t.Fatal(err)
	}
	b = payload(t, request(t, s, "PATCH", path, token, `{"notify_new_orders":false}`), 200)
	if b["name"] != "Notifications" || b["notify_new_orders"] != false {
		t.Fatal(b)
	}
	if err = s.db.QueryRow("SELECT count(*) FROM cabinet_notification_outbox").Scan(&count); err != nil || count != 0 {
		t.Fatal("pending notification not cancelled")
	}
	tx, err = s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err = queueOrderNotification(context.Background(), tx, id, "notify-order", telegramUser{ID: 789}, nil); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = s.db.QueryRow("SELECT count(*) FROM cabinet_notification_outbox").Scan(&count); err != nil || count != 0 {
		t.Fatal("disabled bot queued a notification")
	}
}

func TestNotificationLink(t *testing.T) {
	s := &Server{}
	for _, base := range []string{"", "http://localhost:8080", "https://localhost", "https://127.0.0.1"} {
		s.config.CabinetURL = base
		if s.notificationURL("bot", "order") != "" {
			t.Fatal("unreachable link emitted")
		}
	}
	s.config.CabinetURL = "https://example.test/"
	if got := s.notificationURL("bot", "order"); got != "https://example.test/#/bots/bot/orders/order" {
		t.Fatal(got)
	}
}
