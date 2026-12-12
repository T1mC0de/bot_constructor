package cabinet

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	_ "github.com/lib/pq"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testServer(t *testing.T) *Server {
	t.Helper()
	dsn := os.Getenv("POSTGRES_STORE_TEST_DSN")
	if dsn == "" {
		t.Skip("run dev/cabinet/check.sh")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`TRUNCATE cabinet_updates,cabinet_events,cabinet_dialogs,cabinet_orders,cabinet_connections,cabinet_bots,cabinet_links,cabinet_sessions,cabinet_challenges,cabinet_users CASCADE`)
	if err != nil {
		t.Fatal(err)
	}
	return New(db, Config{ManagerToken: "manager-token", ManagerUsername: "ManagerBot", ManagerSecret: "manager-secret", PublicURL: "https://example.test", EncryptionKey: []byte(strings.Repeat("x", 32))})
}
func request(t *testing.T, s *Server, method, path, token, body string, headers ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:12345"
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}
func payload(t *testing.T, w *httptest.ResponseRecorder, status int) map[string]any {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d want %d: %s", w.Code, status, w.Body)
	}
	var value map[string]any
	if status != 204 && w.Body.String() != "null\n" {
		if err := json.Unmarshal(w.Body.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
	}
	return value
}
func login(t *testing.T, s *Server, email string) (string, string) {
	t.Helper()
	var code string
	s.sendCode = func(_ context.Context, _ string, value string, _ string) error { code = value; return nil }
	challenge := payload(t, request(t, s, "POST", "/api/v2/auth/challenges", "", fmt.Sprintf(`{"email":%q}`, email)), 202)
	id := challenge["challenge_id"].(string)
	body := fmt.Sprintf(`{"challenge_id":%q,"code":%q}`, id, code)
	session := payload(t, request(t, s, "POST", "/api/v2/auth/sessions", "", body), 201)
	payload(t, request(t, s, "POST", "/api/v2/auth/sessions", "", body), 401)
	return session["access_token"].(string), session["user"].(map[string]any)["id"].(string)
}
func TestCabinetOwnershipAndPersistence(t *testing.T) {
	s := testServer(t)
	alice, aliceID := login(t, s, "alice@example.test")
	bob, _ := login(t, s, "bob@example.test")
	payload(t, request(t, s, "GET", "/api/v2/bots", "", ""), 401)
	bot := payload(t, request(t, s, "POST", "/api/v2/bots", alice, `{"name":"Цветы","template_id":"orders"}`), 201)
	id := bot["id"].(string)
	second := payload(t, request(t, s, "POST", "/api/v2/bots", alice, `{"name":"Запись","template_id":"booking"}`), 201)
	if second["id"] == id {
		t.Fatal("draft identities reused")
	}
	for _, path := range []string{"", "/survey", "/orders", "/statistics", "/share", "/connection"} {
		payload(t, request(t, s, "GET", "/api/v2/bots/"+id+path, bob, ""), 404)
	}
	payload(t, request(t, s, "DELETE", "/api/v2/bots/"+id, bob, ""), 404)
	survey := `{"greeting":"Привет!","questions":[{"id":"q1","text":"Какой букет?","options":["Розы","Тюльпаны"]}]}`
	payload(t, request(t, s, "PUT", "/api/v2/bots/"+id+"/survey", alice, survey, "If-Match", "1"), 200)
	payload(t, request(t, s, "PUT", "/api/v2/bots/"+id+"/survey", alice, survey, "If-Match", "1"), 409)
	var revision int
	if err := s.db.QueryRow("SELECT revision FROM cabinet_bots WHERE id=$1", id).Scan(&revision); err != nil || revision != 2 {
		t.Fatalf("revision %d %v", revision, err)
	}
	if _, err := s.db.Exec(`INSERT INTO cabinet_orders(id,bot_id,tg_user_id,username,answers) VALUES('order-1',$1,123,'buyer','[]')`, id); err != nil {
		t.Fatal(err)
	}
	path := "/api/v2/bots/" + id + "/orders/order-1/status"
	payload(t, request(t, s, "PATCH", path, bob, `{"status":"done"}`), 404)
	payload(t, request(t, s, "PATCH", path, alice, `{"status":"invalid"}`), 400)
	payload(t, request(t, s, "PATCH", path, alice, `{"status":"in_progress"}`), 200)
	fresh := New(s.db, s.config)
	order := payload(t, request(t, fresh, "GET", "/api/v2/bots/"+id+"/orders/order-1", alice, ""), 200)
	if order["status"] != "in_progress" {
		t.Fatal("status not persisted")
	}
	stats := payload(t, request(t, s, "GET", "/api/v2/bots/"+id+"/statistics", alice, ""), 200)
	if stats["started"] != float64(0) || stats["conversion"] != float64(0) {
		t.Fatal(stats)
	}
	payload(t, request(t, s, "POST", "/api/v2/bots/"+id+"/publish", alice, ""), 409)
	payload(t, request(t, s, "DELETE", "/api/v2/bots/"+id, alice, ""), 204)
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM cabinet_orders WHERE bot_id=$1", id).Scan(&count); err != nil || count != 0 {
		t.Fatal("delete did not cascade")
	}
	if err := s.db.QueryRow("SELECT count(*) FROM cabinet_bots WHERE owner_id=$1", aliceID).Scan(&count); err != nil || count != 1 {
		t.Fatal("other bot removed")
	}
	payload(t, request(t, s, "DELETE", "/api/v2/auth/session", alice, ""), 204)
	payload(t, request(t, s, "GET", "/api/v2/me", alice, ""), 401)
}
func TestOTPAttemptsAndRateLimit(t *testing.T) {
	s := testServer(t)
	s.sendCode = func(context.Context, string, string, string) error { return nil }
	challenge := payload(t, request(t, s, "POST", "/api/v2/auth/challenges", "", `{"email":"owner@example.test"}`), 202)
	payload(t, request(t, s, "POST", "/api/v2/auth/challenges", "", `{"email":"owner@example.test"}`), 429)
	for i := 0; i < 6; i++ {
		payload(t, request(t, s, "POST", "/api/v2/auth/sessions", "", fmt.Sprintf(`{"challenge_id":%q,"code":"wrong"}`, challenge["challenge_id"])), 401)
	}
}
func TestManagerAndBuyerFlow(t *testing.T) {
	for _, mode := range []string{"webhook", "polling"} {
		t.Run(mode, func(t *testing.T) { managerAndBuyerFlow(t, mode) })
	}
}
func managerAndBuyerFlow(t *testing.T, mode string) {
	s := testServer(t)
	if mode == "polling" {
		s.config.TelegramTransport = "polling"
		s.config.PublicURL = ""
	}
	token, userID := login(t, s, "owner@example.test")
	link := payload(t, request(t, s, "POST", "/api/v2/me/telegram-link", token, ""), 201)
	nonce := strings.Split(link["url"].(string), "start=link_")[1]
	var mu sync.Mutex
	calls := []string{}
	s.http = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		calls = append(calls, filepath.Base(r.URL.Path))
		mu.Unlock()
		result := "true"
		if strings.HasSuffix(r.URL.Path, "/getManagedBotToken") {
			result = `"buyer-token"`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":` + result + `}`)), Header: make(http.Header)}, nil
	})}
	managerPath := "/api/v2/telegram/manager/webhook"
	linkBody := fmt.Sprintf(`{"update_id":1,"message":{"from":{"id":123},"chat":{"id":123,"type":"private"},"text":"/start link_%s"}}`, nonce)
	payload(t, request(t, s, "POST", managerPath, "", linkBody, "X-Telegram-Bot-Api-Secret-Token", "wrong"), 401)
	payload(t, request(t, s, "POST", managerPath, "", linkBody, "X-Telegram-Bot-Api-Secret-Token", "manager-secret"), 200)
	var telegramID int64
	if err := s.db.QueryRow("SELECT telegram_id FROM cabinet_users WHERE id=$1", userID).Scan(&telegramID); err != nil || telegramID != 123 {
		t.Fatal(telegramID, err)
	}
	bot := payload(t, request(t, s, "POST", "/api/v2/bots", token, `{"name":"Flowers"}`), 201)
	id := bot["id"].(string)
	if bot["notify_new_orders"] != false {
		t.Fatal("notifications must default off")
	}
	prefix := "/api/v2/bots/" + id
	payload(t, request(t, s, "PATCH", prefix, token, `{"notify_new_orders":true}`), 200)
	payload(t, request(t, s, "POST", prefix+"/connection", token, `{"username":"flowers_demo_bot"}`), 201)
	managed := `{"update_id":2,"managed_bot":{"user":{"id":123},"bot":{"id":456,"is_bot":true,"username":"edited_demo_bot"}}}`
	payload(t, request(t, s, "POST", managerPath, "", managed, "X-Telegram-Bot-Api-Secret-Token", "manager-secret"), 200)
	payload(t, request(t, s, "POST", managerPath, "", managed, "X-Telegram-Bot-Api-Secret-Token", "manager-secret"), 200)
	payload(t, request(t, s, "POST", prefix+"/publish", token, ""), 200)
	share := payload(t, request(t, s, "GET", prefix+"/share", token, ""), 200)
	if share["url"] != "https://t.me/edited_demo_bot" {
		t.Fatal("edited Telegram username lost")
	}
	var webhookSecret string
	var encrypted []byte
	if err := s.db.QueryRow("SELECT webhook_secret,token FROM cabinet_bots WHERE id=$1", id).Scan(&webhookSecret, &encrypted); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encrypted), "buyer-token") {
		t.Fatal("plaintext token stored")
	}
	buyerPath := "/api/v2/telegram/bots/" + id + "/webhook"
	for i, text := range []string{"/start", "Розы", "Завтра", "@buyer"} {
		body := fmt.Sprintf(`{"update_id":%d,"message":{"from":{"id":789,"username":"buyer"},"chat":{"id":789,"type":"private"},"text":%q}}`, i+10, text)
		for retry := 0; retry < 2; retry++ {
			payload(t, request(t, s, "POST", buyerPath, "", body, "X-Telegram-Bot-Api-Secret-Token", webhookSecret), 200)
		}
	}
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM cabinet_orders WHERE bot_id=$1", id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate orders %d %v", count, err)
	}
	if err := s.db.QueryRow("SELECT count(*) FROM cabinet_notification_outbox").Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate or missing notification", count, err)
	}
	s.config.CabinetURL = "https://cabinet.example.test"
	s.http = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["chat_id"] != float64(123) || !strings.Contains(r.URL.Path, "manager-token/sendMessage") {
			t.Fatal("wrong notification recipient")
		}
		text := body["text"].(string)
		for _, answer := range []string{"Розы", "Завтра", "@buyer", "Flowers"} {
			if !strings.Contains(text, answer) {
				t.Fatal("missing answer", answer)
			}
		}
		if body["reply_markup"] == nil {
			t.Fatal("missing cabinet link")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":true}`)), Header: make(http.Header)}, nil
	})}
	if delivered, err := s.deliverNotification(context.Background()); err != nil || !delivered {
		t.Fatal(delivered, err)
	}
	if delivered, err := s.deliverNotification(context.Background()); err != nil || delivered {
		t.Fatal("notification repeated", err)
	}
	stats := payload(t, request(t, s, "GET", prefix+"/statistics?days=30", token, ""), 200)
	if stats["started"] != float64(1) || stats["answered"] != float64(1) || stats["submitted"] != float64(1) || stats["conversion"] != float64(1) {
		t.Fatal(stats)
	}
}

func TestContractRoutesRequireAuthentication(t *testing.T) {
	s := testServer(t)
	document, err := os.ReadFile("../../../openapi/seller-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]struct {
			Security []map[string]any `json:"security"`
		} `json:"paths"`
	}
	if err = json.Unmarshal(document, &spec); err != nil {
		t.Fatal(err)
	}
	count := 0
	for path, operations := range spec.Paths {
		if !strings.HasPrefix(path, "/api/v2/") {
			continue
		}
		for method, operation := range operations {
			if operation.Security != nil {
				continue
			}
			path = strings.ReplaceAll(path, "{bot_id}", "unknown")
			path = strings.ReplaceAll(path, "{order_id}", "unknown")
			response := request(t, s, strings.ToUpper(method), path, "", "")
			if response.Code != 401 {
				t.Errorf("%s %s returned %d, want registered authenticated route", method, path, response.Code)
			}
			count++
		}
	}
	if count < 20 {
		t.Fatalf("too few authenticated routes checked: %d", count)
	}
}

func TestSurveyConcurrentEdits(t *testing.T) {
	s := testServer(t)
	token, _ := login(t, s, "concurrent@example.test")
	bot := payload(t, request(t, s, "POST", "/api/v2/bots", token, `{"name":"Concurrent"}`), 201)
	path := "/api/v2/bots/" + bot["id"].(string) + "/survey"
	statuses := make(chan int, 2)
	var group sync.WaitGroup
	for i := 0; i < 2; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			statuses <- request(t, s, "PUT", path, token, `{"greeting":"Hello","questions":[{"id":"q","text":"What?"}]}`, "If-Match", "1").Code
		}()
	}
	group.Wait()
	close(statuses)
	counts := map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatalf("concurrent edit outcomes: %v", counts)
	}
}

func TestExplicitRegistrationAndLogin(t *testing.T) {
	s := testServer(t)
	var code string
	s.sendCode = func(_ context.Context, _ string, value string, _ string) error { code = value; return nil }
	challenge := payload(t, request(t, s, "POST", "/api/v2/auth/challenges", "", `{"email":"new@example.test"}`), 202)
	id := challenge["challenge_id"].(string)
	verify := func(intent, name, value string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"challenge_id": id, "code": value, "intent": intent, "name": name})
		return request(t, s, "POST", "/api/v2/auth/sessions", "", string(body))
	}
	payload(t, verify("register", " ", code), 400)
	payload(t, verify("login", "", code), 404)
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM cabinet_users").Scan(&count); err != nil || count != 0 {
		t.Fatal("login created an account", err)
	}
	session := payload(t, verify("register", " Анна ", code), 201)
	if session["user"].(map[string]any)["name"] != "Анна" {
		t.Fatal("name not stored")
	}
	payload(t, verify("register", "Анна", code), 401)
	if _, err := s.db.Exec("DELETE FROM cabinet_challenges"); err != nil {
		t.Fatal(err)
	}
	challenge = payload(t, request(t, s, "POST", "/api/v2/auth/challenges", "", `{"email":"new@example.test"}`), 202)
	id = challenge["challenge_id"].(string)
	payload(t, verify("register", "Другое имя", code), 409)
	session = payload(t, verify("login", "", code), 201)
	if session["user"].(map[string]any)["name"] != "Анна" {
		t.Fatal("existing name changed")
	}
}

func TestDeletePollingBotWithoutTelegramAccess(t *testing.T) {
	s := testServer(t)
	token, owner := login(t, s, "delete@example.test")
	s.config.TelegramTransport = "polling"
	bot := payload(t, request(t, s, "POST", "/api/v2/bots", token, `{"name":"Удаление","template_id":"orders"}`), 201)
	id := bot["id"].(string)
	if _, err := s.db.Exec("UPDATE cabinet_bots SET telegram_id=123,username='delete_bot',status='connected' WHERE id=$1 AND owner_id=$2", id, owner); err != nil {
		t.Fatal(err)
	}
	s.http = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("polling delete must not call Telegram")
		return nil, nil
	})}
	payload(t, request(t, s, "DELETE", "/api/v2/bots/"+id, token, ""), 204)
	payload(t, request(t, s, "GET", "/api/v2/bots/"+id, token, ""), 404)
}

func TestChallengeEmailGreeting(t *testing.T) {
	s := testServer(t)
	_, owner := login(t, s, "named@example.test")
	if _, err := s.db.Exec("UPDATE cabinet_users SET name='Анна' WHERE id=$1", owner); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("DELETE FROM cabinet_challenges"); err != nil {
		t.Fatal(err)
	}
	var greeting string
	s.sendCode = func(_ context.Context, _ string, _ string, name string) error { greeting = name; return nil }
	payload(t, request(t, s, "POST", "/api/v2/auth/challenges", "", `{"email":"named@example.test","name":"Другое имя"}`), 202)
	if greeting != "Анна" {
		t.Fatal("saved profile name should take precedence")
	}
	payload(t, request(t, s, "POST", "/api/v2/auth/challenges", "", `{"email":"registration@example.test","name":" Александра "}`), 202)
	if greeting != "Александра" {
		t.Fatal("registration name missing")
	}
	payload(t, request(t, s, "POST", "/api/v2/auth/challenges", "", `{"email":"anonymous@example.test"}`), 202)
	if greeting != "" {
		t.Fatal("unknown name must use a generic greeting")
	}
}
