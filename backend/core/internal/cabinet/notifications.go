package cabinet

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
)

func queueOrderNotification(ctx context.Context, tx *sql.Tx, botID, orderID string, buyer telegramUser, answers []model.Answer) error {
	var enabled bool
	var name string
	if err := tx.QueryRowContext(ctx, "SELECT notify_new_orders,name FROM cabinet_bots WHERE id=$1", botID).Scan(&enabled, &name); err != nil {
		return err
	}
	if !enabled {
		return nil
	}
	customer := fmt.Sprintf("Telegram ID: %d", buyer.ID)
	if buyer.Username != "" {
		customer = "@" + buyer.Username
	}
	var body strings.Builder
	fmt.Fprintf(&body, "Новая заявка · %s\nКлиент: %s\n", name, customer)
	for i, answer := range answers {
		fmt.Fprintf(&body, "\n%d. %s\n%s\n", i+1, answer.QuestionText, answer.Answer)
	}
	// 1800 runes remain below Telegram's 4096 UTF-16-unit limit even for emoji.
	runes := []rune(body.String())
	parts := []string{}
	for len(runes) > 0 {
		n := 1800
		if len(runes) < n {
			n = len(runes)
		}
		parts = append(parts, string(runes[:n]))
		runes = runes[n:]
	}
	payload, err := json.Marshal(parts)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO cabinet_notification_outbox(order_id,messages) VALUES($1,$2)", orderID, string(payload))
	return err
}

// RunNotifications works in both webhook and polling modes. Jobs survive restarts.
func (s *Server) RunNotifications(ctx context.Context) {
	if s.config.ManagerToken == "" {
		return
	}
	for ctx.Err() == nil {
		_, err := s.deliverNotification(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("notification queue processing failed")
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *Server) notificationURL(botID, orderID string) string {
	parsed, err := url.Parse(s.config.CabinetURL)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "::1" {
		return ""
	}
	parsed.Fragment = "/bots/" + url.PathEscape(botID) + "/orders/" + url.PathEscape(orderID)
	return parsed.String()
}

func (s *Server) deliverNotification(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var orderID, botID string
	var recipient int64
	var payload []byte
	var part, attempts int
	err = tx.QueryRowContext(ctx, `SELECT n.order_id,o.bot_id,u.telegram_id,n.messages,n.next_part,n.attempts
 FROM cabinet_notification_outbox n JOIN cabinet_orders o ON o.id=n.order_id
 JOIN cabinet_bots b ON b.id=o.bot_id JOIN cabinet_users u ON u.id=b.owner_id
 WHERE n.delivered_at IS NULL AND n.attempts<8 AND n.next_attempt_at<=now()
 AND b.notify_new_orders AND u.telegram_id IS NOT NULL
 ORDER BY n.created_at,n.order_id LIMIT 1 FOR UPDATE OF n,b SKIP LOCKED`).Scan(&orderID, &botID, &recipient, &payload, &part, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var messages []string
	if err = json.Unmarshal(payload, &messages); err != nil {
		return false, err
	}
	if part >= len(messages) {
		return false, errors.New("invalid notification progress")
	}
	body := map[string]any{"chat_id": recipient, "text": messages[part], "link_preview_options": map[string]bool{"is_disabled": true}}
	if link := s.notificationURL(botID, orderID); link != "" && part == len(messages)-1 {
		body["reply_markup"] = map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "Открыть заявку", "url": link}}}}
	}
	sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	sendErr := s.telegram(sendCtx, s.config.ManagerToken, "sendMessage", body, nil)
	cancel()
	if sendErr != nil {
		delay := 30 * time.Second * time.Duration(1<<attempts)
		if delay > 15*time.Minute {
			delay = 15 * time.Minute
		}
		_, err = tx.ExecContext(ctx, "UPDATE cabinet_notification_outbox SET attempts=attempts+1,next_attempt_at=$2 WHERE order_id=$1", orderID, time.Now().Add(delay))
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE cabinet_notification_outbox SET next_part=next_part+1,attempts=0,
 delivered_at=CASE WHEN next_part+1>=jsonb_array_length(messages) THEN now() END WHERE order_id=$1`, orderID)
	}
	if err != nil {
		return true, err
	}
	return true, tx.Commit()
}
