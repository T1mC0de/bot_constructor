package cabinet

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
)

type Template struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Survey model.Survey `json:"survey"`
}

func templates() []Template {
	result := []Template{}
	for i, name := range []string{"Принимать заказы", "Записывать клиентов", "Собирать заявки"} {
		questions := [][]string{{"Что хотите заказать?", "На какую дату?", "Как с вами связаться?"}, {"На какую услугу?", "В какой день удобно?", "Как с вами связаться?"}, {"Чем можем помочь?", "Расскажите подробнее", "Как с вами связаться?"}}[i]
		survey := model.Survey{Greeting: "Здравствуйте! Помогу оставить заявку."}
		for j, text := range questions {
			survey.Questions = append(survey.Questions, model.Question{ID: strconv.Itoa(j + 1), Text: text})
		}
		result = append(result, Template{ID: []string{"orders", "booking", "leads"}[i], Name: name, Survey: survey})
	}
	return result
}
func (s *Server) templates(w http.ResponseWriter, _ *http.Request, _ User) error {
	return respond(w, 200, map[string]any{"items": templates()})
}

const botColumns = "id,name,status,username,COALESCE(telegram_id,0),created_at,revision,notify_new_orders"

func scanBot(row interface{ Scan(...any) error }) (Bot, error) {
	var b Bot
	err := row.Scan(&b.ID, &b.Name, &b.Status, &b.Username, &b.TelegramID, &b.CreatedAt, &b.Revision, &b.NotifyNewOrders)
	return b, err
}
func (s *Server) owned(r *http.Request, u User) (Bot, error) {
	return scanBot(s.db.QueryRowContext(r.Context(), "SELECT "+botColumns+" FROM cabinet_bots WHERE id=$1 AND owner_id=$2", r.PathValue("bot_id"), u.ID))
}
func validName(name string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(name)) > 0 && utf8.RuneCountInString(name) <= 64
}
func (s *Server) bots(w http.ResponseWriter, r *http.Request, u User) error {
	if r.Method == "POST" {
		var in struct {
			Name       string `json:"name"`
			TemplateID string `json:"template_id"`
		}
		if err := decode(w, r, &in); err != nil {
			return err
		}
		if !validName(in.Name) {
			return bad("название должно содержать от 1 до 64 символов")
		}
		if in.TemplateID == "" {
			in.TemplateID = "orders"
		}
		var survey model.Survey
		for _, template := range templates() {
			if template.ID == in.TemplateID {
				survey = template.Survey
			}
		}
		if len(survey.Questions) == 0 {
			return bad("неизвестный шаблон")
		}
		document, _ := json.Marshal(survey)
		b, err := scanBot(s.db.QueryRowContext(r.Context(), `INSERT INTO cabinet_bots(id,owner_id,name,survey,webhook_secret) VALUES($1,$2,$3,$4,$5) RETURNING `+botColumns, secret(), u.ID, strings.TrimSpace(in.Name), string(document), secret()))
		if err != nil {
			return err
		}
		return respond(w, 201, b)
	}
	rows, err := s.db.QueryContext(r.Context(), "SELECT "+botColumns+" FROM cabinet_bots WHERE owner_id=$1 ORDER BY created_at,id", u.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []Bot{}
	for rows.Next() {
		b, err := scanBot(rows)
		if err != nil {
			return err
		}
		items = append(items, b)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return respond(w, 200, map[string]any{"items": items})
}
func (s *Server) bot(w http.ResponseWriter, r *http.Request, u User) error {
	b, err := s.owned(r, u)
	if err != nil {
		return err
	}
	switch r.Method {
	case "PATCH":
		var in struct {
			Name            *string `json:"name"`
			NotifyNewOrders *bool   `json:"notify_new_orders"`
		}
		if err = decode(w, r, &in); err != nil {
			return err
		}
		if in.Name == nil && in.NotifyNewOrders == nil {
			return bad("передайте название или настройку уведомлений")
		}
		if in.Name != nil {
			if !validName(*in.Name) {
				return bad("название должно содержать от 1 до 64 символов")
			}
			trimmed := strings.TrimSpace(*in.Name)
			in.Name = &trimmed
		}
		if in.NotifyNewOrders != nil && *in.NotifyNewOrders && u.TelegramID == 0 {
			return conflict("сначала подтвердите Telegram через менеджера")
		}
		tx, err := s.db.BeginTx(r.Context(), nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		b, err = scanBot(tx.QueryRowContext(r.Context(), "UPDATE cabinet_bots SET name=COALESCE($3,name),notify_new_orders=COALESCE($4,notify_new_orders) WHERE id=$1 AND owner_id=$2 RETURNING "+botColumns, b.ID, u.ID, in.Name, in.NotifyNewOrders))
		if err != nil {
			return err
		}
		if in.NotifyNewOrders != nil && !*in.NotifyNewOrders {
			if _, err = tx.ExecContext(r.Context(), "DELETE FROM cabinet_notification_outbox WHERE delivered_at IS NULL AND order_id IN (SELECT id FROM cabinet_orders WHERE bot_id=$1)", b.ID); err != nil {
				return err
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	case "DELETE":
		// Remove Telegram delivery first. A failed external call leaves local data retryable.
		if b.TelegramID != 0 && s.config.TelegramTransport != "polling" {
			var encrypted []byte
			if err = s.db.QueryRowContext(r.Context(), "SELECT token FROM cabinet_bots WHERE id=$1 AND owner_id=$2", b.ID, u.ID).Scan(&encrypted); err != nil {
				return err
			}
			token, err := s.unseal(encrypted)
			if err != nil {
				return err
			}
			if err = s.telegram(r.Context(), token, "deleteWebhook", map[string]any{"drop_pending_updates": true}, nil); err != nil {
				return unavailable()
			}
		}
		_, err = s.db.ExecContext(r.Context(), "DELETE FROM cabinet_bots WHERE id=$1 AND owner_id=$2", b.ID, u.ID)
		if err != nil {
			return err
		}
		return respond(w, 204, nil)
	}
	return respond(w, 200, b)
}
func (s *Server) survey(w http.ResponseWriter, r *http.Request, u User) error {
	b, err := s.owned(r, u)
	if err != nil {
		return err
	}
	if r.Method == "PUT" {
		revision, err := strconv.ParseInt(r.Header.Get("If-Match"), 10, 64)
		if err != nil || revision < 1 {
			return bad("нужен If-Match с revision бота")
		}
		body := json.RawMessage{}
		if err = decode(w, r, &body); err != nil {
			return err
		}
		survey, invalid := model.ParseSurvey(body)
		if len(invalid) > 0 {
			return bad(invalid[0].Message)
		}
		document, _ := json.Marshal(survey)
		result, err := s.db.ExecContext(r.Context(), "UPDATE cabinet_bots SET survey=$3,revision=revision+1 WHERE id=$1 AND owner_id=$2 AND revision=$4", b.ID, u.ID, string(document), revision)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			return conflict("анкета изменилась, загрузите актуальную версию")
		}
	}
	var document json.RawMessage
	if err = s.db.QueryRowContext(r.Context(), "SELECT survey FROM cabinet_bots WHERE id=$1 AND owner_id=$2", b.ID, u.ID).Scan(&document); err != nil {
		return err
	}
	return respond(w, 200, document)
}
func (s *Server) lifecycle(w http.ResponseWriter, r *http.Request, u User) error {
	b, err := s.owned(r, u)
	if err != nil {
		return err
	}
	status := "paused"
	if strings.HasSuffix(r.URL.Path, "/publish") {
		if b.TelegramID == 0 {
			return conflict("сначала подключите бота через менеджера")
		}
		var body []byte
		if err = s.db.QueryRowContext(r.Context(), "SELECT survey FROM cabinet_bots WHERE id=$1", b.ID).Scan(&body); err != nil {
			return err
		}
		if _, invalid := model.ParseSurvey(body); len(invalid) > 0 {
			return conflict("анкета не готова к публикации")
		}
		status = "active"
	} else if b.TelegramID == 0 {
		return conflict("бот ещё не подключён")
	}
	b, err = scanBot(s.db.QueryRowContext(r.Context(), "UPDATE cabinet_bots SET status=$3 WHERE id=$1 AND owner_id=$2 RETURNING "+botColumns, b.ID, u.ID, status))
	if err != nil {
		return err
	}
	return respond(w, 200, b)
}
func (s *Server) share(w http.ResponseWriter, r *http.Request, u User) error {
	b, err := s.owned(r, u)
	if err != nil {
		return err
	}
	if b.Status != "active" || b.Username == "" {
		return conflict("бот не опубликован")
	}
	return respond(w, 200, map[string]string{"url": "https://t.me/" + url.PathEscape(b.Username)})
}

type Order struct {
	ID             string         `json:"id"`
	ReceivedAt     time.Time      `json:"received_at"`
	TelegramUserID int64          `json:"tg_user_id"`
	Username       string         `json:"username"`
	Answers        []model.Answer `json:"answers"`
	Status         string         `json:"status"`
}

const orderColumns = "id,received_at,tg_user_id,username,answers,status"

func scanOrder(row interface{ Scan(...any) error }) (Order, error) {
	var order Order
	var answers []byte
	err := row.Scan(&order.ID, &order.ReceivedAt, &order.TelegramUserID, &order.Username, &answers, &order.Status)
	if err != nil {
		return order, err
	}
	err = json.Unmarshal(answers, &order.Answers)
	return order, err
}
func validStatus(status string) bool {
	return status == "new" || status == "in_progress" || status == "done"
}
func (s *Server) orders(w http.ResponseWriter, r *http.Request, u User) error {
	b, err := s.owned(r, u)
	if err != nil {
		return err
	}
	status := r.URL.Query().Get("status")
	if status != "" && !validStatus(status) {
		return bad("неизвестный статус")
	}
	limit := 20
	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil || limit < 1 || limit > 100 {
			return bad("limit от 1 до 100")
		}
	}
	cursor := r.URL.Query().Get("cursor")
	rows, err := s.db.QueryContext(r.Context(), "SELECT "+orderColumns+" FROM cabinet_orders WHERE bot_id=$1 AND ($2='' OR status=$2) AND ($3='' OR id>$3) ORDER BY id LIMIT $4", b.ID, status, cursor, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []Order{}
	for rows.Next() {
		order, err := scanOrder(rows)
		if err != nil {
			return err
		}
		items = append(items, order)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	next := ""
	if len(items) > limit {
		items = items[:limit]
		next = items[len(items)-1].ID
	}
	return respond(w, 200, map[string]any{"items": items, "next_cursor": next})
}
func (s *Server) order(w http.ResponseWriter, r *http.Request, u User) error {
	b, err := s.owned(r, u)
	if err != nil {
		return err
	}
	id := r.PathValue("order_id")
	if r.Method == "PATCH" {
		var in struct {
			Status string `json:"status"`
		}
		if err = decode(w, r, &in); err != nil {
			return err
		}
		if !validStatus(in.Status) {
			return bad("неизвестный статус")
		}
		result, err := s.db.ExecContext(r.Context(), "UPDATE cabinet_orders SET status=$3 WHERE bot_id=$1 AND id=$2", b.ID, id, in.Status)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count == 0 {
			return sql.ErrNoRows
		}
	}
	order, err := scanOrder(s.db.QueryRowContext(r.Context(), "SELECT "+orderColumns+" FROM cabinet_orders WHERE bot_id=$1 AND id=$2", b.ID, id))
	if err != nil {
		return err
	}
	return respond(w, 200, order)
}
func (s *Server) statistics(w http.ResponseWriter, r *http.Request, u User) error {
	b, err := s.owned(r, u)
	if err != nil {
		return err
	}
	days := 7
	if value := r.URL.Query().Get("days"); value != "" {
		days, err = strconv.Atoi(value)
		if err != nil || (days != 7 && days != 30) {
			return bad("days должен быть 7 или 30")
		}
	}
	start := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -days+1)
	result := map[string]any{"started": 0, "answered": 0, "submitted": 0, "conversion": float64(0)}
	counts := map[string]int64{}
	rows, err := s.db.QueryContext(r.Context(), "SELECT kind,count(DISTINCT user_id) FROM cabinet_events WHERE bot_id=$1 AND day >= $2 GROUP BY kind", b.ID, start)
	if err != nil {
		return err
	}
	for rows.Next() {
		var kind string
		var count int64
		if err = rows.Scan(&kind, &count); err != nil {
			rows.Close()
			return err
		}
		counts[kind] = count
		result[kind] = count
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if counts["started"] > 0 {
		result["conversion"] = float64(counts["submitted"]) / float64(counts["started"])
	}
	byDay := []map[string]any{}
	for i := 0; i < days; i++ {
		byDay = append(byDay, map[string]any{"date": start.AddDate(0, 0, i).Format("2006-01-02"), "started": int64(0), "answered": int64(0), "submitted": int64(0)})
	}
	rows, err = s.db.QueryContext(r.Context(), "SELECT day,kind,count(*) FROM cabinet_events WHERE bot_id=$1 AND day >= $2 GROUP BY day,kind", b.ID, start)
	if err != nil {
		return err
	}
	for rows.Next() {
		var day time.Time
		var kind string
		var count int64
		if err = rows.Scan(&day, &kind, &count); err != nil {
			rows.Close()
			return err
		}
		index := int(day.Sub(start).Hours() / 24)
		if index >= 0 && index < days {
			byDay[index][kind] = count
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	statuses := map[string]int64{"new": 0, "in_progress": 0, "done": 0}
	rows, err = s.db.QueryContext(r.Context(), "SELECT status,count(*) FROM cabinet_orders WHERE bot_id=$1 AND received_at >= $2 GROUP BY status", b.ID, start)
	if err != nil {
		return err
	}
	for rows.Next() {
		var status string
		var count int64
		if err = rows.Scan(&status, &count); err != nil {
			rows.Close()
			return err
		}
		statuses[status] = count
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	result["by_day"], result["by_status"] = byDay, statuses
	return respond(w, 200, result)
}
