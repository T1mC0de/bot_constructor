package cabinet

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
)

var botUsername = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{1,28}[Bb][Oo][Tt]$`)

func (s *Server) managerReady() bool {
	c := s.config
	parsed, err := url.Parse(c.PublicURL)
	return c.ManagerToken != "" && c.ManagerUsername != "" && c.ManagerSecret != "" && len(c.EncryptionKey) == 32 && (c.TelegramTransport == "polling" || (err == nil && parsed.Scheme == "https" && parsed.Host != ""))
}
func (s *Server) telegramLink(w http.ResponseWriter, r *http.Request, u User) error {
	if !s.managerReady() {
		return unavailable()
	}
	token, expires := secret(), time.Now().UTC().Add(10*time.Minute)
	_, err := s.db.ExecContext(r.Context(), "INSERT INTO cabinet_links(digest,user_id,expires_at) VALUES($1,$2,$3)", digest(token), u.ID, expires)
	if err != nil {
		return err
	}
	return respond(w, 201, map[string]any{"url": "https://t.me/" + s.config.ManagerUsername + "?start=link_" + token, "expires_at": expires})
}
func (s *Server) connection(w http.ResponseWriter, r *http.Request, u User) error {
	b, err := s.owned(r, u)
	if err != nil {
		return err
	}
	if !s.managerReady() {
		return unavailable()
	}
	if r.Method == "POST" {
		var in struct {
			Username string `json:"username"`
		}
		if err = decode(w, r, &in); err != nil {
			return err
		}
		if !botUsername.MatchString(in.Username) {
			return bad("никнейм: 5–32 латинских символа, цифры и _, окончание bot")
		}
		if u.TelegramID == 0 {
			return conflict("сначала подтвердите Telegram через менеджера")
		}
		if b.TelegramID != 0 {
			return conflict("бот уже подключён")
		}
		tx, err := s.db.BeginTx(r.Context(), nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock($1)", u.TelegramID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(r.Context(), "DELETE FROM cabinet_connections WHERE telegram_owner=$1 AND status='pending' AND expires_at<=now()", u.TelegramID); err != nil {
			return err
		}
		var pending string
		err = tx.QueryRowContext(r.Context(), "SELECT bot_id FROM cabinet_connections WHERE telegram_owner=$1 AND status='pending'", u.TelegramID).Scan(&pending)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if pending != "" && pending != b.ID {
			return conflict("завершите или дождитесь истечения другого подключения")
		}
		expires := time.Now().UTC().Add(15 * time.Minute)
		link := "https://t.me/newbot/" + s.config.ManagerUsername + "/" + url.PathEscape(in.Username) + "?name=" + url.QueryEscape(b.Name)
		if _, err = tx.ExecContext(r.Context(), `INSERT INTO cabinet_connections(bot_id,telegram_owner,username,expires_at,url) VALUES($1,$2,$3,$4,$5)
  ON CONFLICT(bot_id) DO UPDATE SET telegram_owner=EXCLUDED.telegram_owner,username=EXCLUDED.username,expires_at=EXCLUDED.expires_at,url=EXCLUDED.url,status='pending'`, b.ID, u.TelegramID, in.Username, expires, link); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		return respond(w, 201, map[string]any{"status": "pending", "url": link, "expires_at": expires})
	}
	var status, link string
	var expires time.Time
	if err = s.db.QueryRowContext(r.Context(), "SELECT status,url,expires_at FROM cabinet_connections WHERE bot_id=$1", b.ID).Scan(&status, &link, &expires); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"status": status, "url": link, "expires_at": expires})
}
func (s *Server) telegram(ctx context.Context, token, method string, body any, result any) error {
	return s.telegramCall(ctx, token, method, body, result, nil)
}

// telegramCall optionally reports Telegram's numeric error code, never its credential-bearing URL.
func (s *Server) telegramCall(ctx context.Context, token, method string, body any, result any, code *int) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.telegram.org/bot"+token+"/"+method, bytes.NewReader(payload))
	if err != nil {
		return unavailable()
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := s.http.Do(req)
	if err != nil {
		return unavailable()
	}
	defer response.Body.Close()
	var envelope struct {
		OK        bool            `json:"ok"`
		ErrorCode int             `json:"error_code"`
		Result    json.RawMessage `json:"result"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&envelope); err != nil {
		return unavailable()
	}
	if !envelope.OK || response.StatusCode != 200 {
		if code != nil {
			*code = envelope.ErrorCode
			if *code == 0 {
				*code = response.StatusCode
			}
		}
		return unavailable()
	}
	if result != nil {
		return json.Unmarshal(envelope.Result, result)
	}
	return nil
}

type telegramUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	IsBot    bool   `json:"is_bot"`
}
type telegramMessage struct {
	From telegramUser `json:"from"`
	Chat struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	Text string `json:"text"`
}
type telegramUpdate struct {
	UpdateID   int64            `json:"update_id"`
	Message    *telegramMessage `json:"message"`
	ManagedBot *struct {
		User telegramUser `json:"user"`
		Bot  telegramUser `json:"bot"`
	} `json:"managed_bot"`
}

func telegramDecode(w http.ResponseWriter, r *http.Request, expected string) (telegramUpdate, error) {
	var update telegramUpdate
	actual := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if expected == "" || subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
		return update, failure{401, "неверный webhook secret"}
	}
	// Telegram may add fields independently of the seller contract.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&update); err != nil || update.UpdateID < 0 {
		return update, bad("некорректное событие Telegram")
	}
	return update, nil
}
func remember(ctx context.Context, tx *sql.Tx, source string, id int64) (bool, error) {
	result, err := tx.ExecContext(ctx, "INSERT INTO cabinet_updates(source,update_id) VALUES($1,$2) ON CONFLICT DO NOTHING", source, id)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}
func (s *Server) managerUpdate(w http.ResponseWriter, r *http.Request, _ User) error {
	if !s.managerReady() {
		return unavailable()
	}
	update, err := telegramDecode(w, r, s.config.ManagerSecret)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	fresh, err := remember(r.Context(), tx, "manager", update.UpdateID)
	if err != nil {
		return err
	}
	if !fresh {
		return respond(w, 200, nil)
	}
	if message := update.Message; message != nil && message.Chat.Type == "private" && !message.From.IsBot && message.From.ID > 0 && strings.HasPrefix(message.Text, "/start link_") {
		nonce := strings.TrimPrefix(message.Text, "/start link_")
		var owner string
		err = tx.QueryRowContext(r.Context(), "DELETE FROM cabinet_links WHERE digest=$1 AND expires_at>now() RETURNING user_id", digest(nonce)).Scan(&owner)
		if errors.Is(err, sql.ErrNoRows) {
			return respond(w, 200, nil)
		}
		if err != nil {
			return err
		}
		// A rejected old link is a completed update, not a reason to block all newer events.
		if _, err = tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock($1)", message.From.ID); err != nil {
			return err
		}
		var taken bool
		if err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM cabinet_users WHERE telegram_id=$1 AND id<>$2)", message.From.ID, owner).Scan(&taken); err != nil {
			return err
		}
		if taken {
			if err = tx.Commit(); err != nil {
				return err
			}
			slog.Warn("Telegram link rejected: identity already bound", "update_id", update.UpdateID)
			return respond(w, 200, nil)
		}
		// Rebinding cannot silently move an established identity to a different person.
		result, err := tx.ExecContext(r.Context(), "UPDATE cabinet_users SET telegram_id=$2 WHERE id=$1 AND (telegram_id IS NULL OR telegram_id=$2)", owner, message.From.ID)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			if err = tx.Commit(); err != nil {
				return err
			}
			slog.Warn("Telegram link rejected: account already bound", "update_id", update.UpdateID)
			return respond(w, 200, nil)
		}
		if err = s.telegram(r.Context(), s.config.ManagerToken, "sendMessage", map[string]any{"chat_id": message.Chat.ID, "text": "Telegram подтверждён. Вернитесь в конструктор и создайте бота."}, nil); err != nil {
			return err
		}
	}
	if managed := update.ManagedBot; managed != nil && managed.User.ID > 0 && managed.Bot.ID > 0 && managed.Bot.IsBot {
		// A transfer away from a known owner disables the old service association.
		if _, err = tx.ExecContext(r.Context(), `UPDATE cabinet_bots b SET status='paused' FROM cabinet_users u
  WHERE b.owner_id=u.id AND b.telegram_id=$1 AND u.telegram_id<>$2`, managed.Bot.ID, managed.User.ID); err != nil {
			return err
		}
		var id, webhookSecret string
		err = tx.QueryRowContext(r.Context(), `SELECT b.id,b.webhook_secret FROM cabinet_bots b
  JOIN cabinet_connections c ON c.bot_id=b.id JOIN cabinet_users u ON u.id=b.owner_id
  WHERE c.telegram_owner=$1 AND u.telegram_id=$1 AND c.status='pending' AND c.expires_at>now() AND b.telegram_id IS NULL FOR UPDATE OF b,c`, managed.User.ID).Scan(&id, &webhookSecret)
		if errors.Is(err, sql.ErrNoRows) {
			// Token changes for already linked bots are applied to that exact bot.
			err = tx.QueryRowContext(r.Context(), `SELECT b.id,b.webhook_secret FROM cabinet_bots b JOIN cabinet_users u ON u.id=b.owner_id WHERE b.telegram_id=$1 AND u.telegram_id=$2 FOR UPDATE OF b`, managed.Bot.ID, managed.User.ID).Scan(&id, &webhookSecret)
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil {
			var token string
			var telegramCode int
			if err = s.telegramCall(r.Context(), s.config.ManagerToken, "getManagedBotToken", map[string]any{"user_id": managed.Bot.ID}, &token, &telegramCode); err != nil {
				if telegramCode == 400 || telegramCode == 403 || telegramCode == 404 {
					// The bot may have been deleted, transferred or removed from this manager since the update.
					// Keep the current pending connection so a newer valid event can finish it.
					if err = tx.Commit(); err != nil {
						return err
					}
					slog.Warn("Managed bot event skipped: access no longer available", "update_id", update.UpdateID, "telegram_code", telegramCode)
					return respond(w, 200, nil)
				}
				return err
			}
			encrypted, err := s.seal(token)
			if err != nil {
				return err
			}
			if s.config.TelegramTransport == "polling" {
				err = s.telegram(r.Context(), token, "deleteWebhook", map[string]any{"drop_pending_updates": false}, nil)
			} else {
				err = s.telegram(r.Context(), token, "setWebhook", map[string]any{"url": strings.TrimRight(s.config.PublicURL, "/") + "/api/v2/telegram/bots/" + id + "/webhook", "secret_token": webhookSecret, "allowed_updates": []string{"message"}}, nil)
			}
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(r.Context(), `UPDATE cabinet_bots SET telegram_id=$2,username=$3,token=$4,status=CASE WHEN status='draft' THEN 'connected' ELSE status END WHERE id=$1`, id, managed.Bot.ID, managed.Bot.Username, encrypted); err != nil {
				return err
			}
			if _, err = tx.ExecContext(r.Context(), "UPDATE cabinet_connections SET status='connected' WHERE bot_id=$1", id); err != nil {
				return err
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return respond(w, 200, nil)
}
func event(ctx context.Context, tx *sql.Tx, id string, user int64, kind string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO cabinet_events(bot_id,user_id,kind) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", id, user, kind)
	return err
}
func (s *Server) buyerUpdate(w http.ResponseWriter, r *http.Request, _ User) error {
	id := r.PathValue("bot_id")
	var expected string
	if err := s.db.QueryRowContext(r.Context(), "SELECT webhook_secret FROM cabinet_bots WHERE id=$1", id).Scan(&expected); err != nil {
		return err
	}
	update, err := telegramDecode(w, r, expected)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	fresh, err := remember(r.Context(), tx, id, update.UpdateID)
	if err != nil {
		return err
	}
	if !fresh {
		return respond(w, 200, nil)
	}
	message := update.Message
	if message == nil || message.Chat.Type != "private" || message.From.IsBot || message.From.ID <= 0 {
		if err = tx.Commit(); err != nil {
			return err
		}
		return respond(w, 200, nil)
	}
	// Serialize lifecycle, survey snapshots and chat progress for this bot.
	var status string
	var document, encrypted []byte
	err = tx.QueryRowContext(r.Context(), "SELECT status,survey,token FROM cabinet_bots WHERE id=$1 FOR UPDATE", id).Scan(&status, &document, &encrypted)
	if err != nil {
		return err
	}
	if status != "active" {
		if err = tx.Commit(); err != nil {
			return err
		}
		return respond(w, 200, nil)
	}
	token, err := s.unseal(encrypted)
	if err != nil {
		return err
	}
	var survey model.Survey
	var answers []model.Answer
	var reply string
	var options []string
	if message.Text == "/start" {
		if err = json.Unmarshal(document, &survey); err != nil {
			return err
		}
		if len(survey.Questions) == 0 {
			return conflict("анкета пуста")
		}
		if _, err = tx.ExecContext(r.Context(), `INSERT INTO cabinet_dialogs(bot_id,chat_id,survey) VALUES($1,$2,$3) ON CONFLICT(bot_id,chat_id) DO UPDATE SET survey=EXCLUDED.survey,answers='[]'`, id, message.Chat.ID, string(document)); err != nil {
			return err
		}
		if err = event(r.Context(), tx, id, message.From.ID, "started"); err != nil {
			return err
		}
		reply = survey.Greeting + "\n\n" + survey.Questions[0].Text
		options = survey.Questions[0].Options
	} else {
		var answerJSON []byte
		err = tx.QueryRowContext(r.Context(), "SELECT survey,answers FROM cabinet_dialogs WHERE bot_id=$1 AND chat_id=$2 FOR UPDATE", id, message.Chat.ID).Scan(&document, &answerJSON)
		if errors.Is(err, sql.ErrNoRows) {
			reply = "Нажмите /start, чтобы оставить заявку."
		} else {
			if err != nil {
				return err
			}
			if err = json.Unmarshal(document, &survey); err != nil {
				return err
			}
			if err = json.Unmarshal(answerJSON, &answers); err != nil {
				return err
			}
			if len(answers) >= len(survey.Questions) {
				return conflict("диалог уже завершён")
			}
			question := survey.Questions[len(answers)]
			text := strings.TrimSpace(message.Text)
			if text == "" || utf8.RuneCountInString(text) > 1000 {
				reply = "Напишите ответ от 1 до 1000 символов.\n" + question.Text
				options = question.Options
			} else {
				answers = append(answers, model.Answer{QuestionID: question.ID, QuestionText: question.Text, Answer: text})
				if err = event(r.Context(), tx, id, message.From.ID, "answered"); err != nil {
					return err
				}
				answerJSON, _ = json.Marshal(answers)
				if len(answers) == len(survey.Questions) {
					orderID := secret()
					if _, err = tx.ExecContext(r.Context(), "INSERT INTO cabinet_orders(id,bot_id,tg_user_id,username,answers) VALUES($1,$2,$3,$4,$5)", orderID, id, message.From.ID, message.From.Username, string(answerJSON)); err != nil {
						return err
					}
					if err = queueOrderNotification(r.Context(), tx, id, orderID, message.From, answers); err != nil {
						return err
					}
					if _, err = tx.ExecContext(r.Context(), "DELETE FROM cabinet_dialogs WHERE bot_id=$1 AND chat_id=$2", id, message.Chat.ID); err != nil {
						return err
					}
					if err = event(r.Context(), tx, id, message.From.ID, "submitted"); err != nil {
						return err
					}
					reply = "Спасибо! Заявка отправлена."
				} else {
					if _, err = tx.ExecContext(r.Context(), "UPDATE cabinet_dialogs SET answers=$3 WHERE bot_id=$1 AND chat_id=$2", id, message.Chat.ID, string(answerJSON)); err != nil {
						return err
					}
					next := survey.Questions[len(answers)]
					reply = next.Text
					options = next.Options
				}
			}
		}
	}
	markup := map[string]any{"remove_keyboard": true}
	if len(options) > 0 {
		rows := [][]map[string]string{}
		for _, option := range options {
			rows = append(rows, []map[string]string{{"text": option}})
		}
		markup = map[string]any{"keyboard": rows, "resize_keyboard": true, "one_time_keyboard": true}
	}
	if err = s.telegram(r.Context(), token, "sendMessage", map[string]any{"chat_id": message.Chat.ID, "text": reply, "reply_markup": markup}, nil); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return respond(w, 200, nil)
}
