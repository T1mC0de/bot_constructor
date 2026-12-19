package cabinet

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestSellerAccessMatrix(t *testing.T) {
	s := testServer(t)
	a, _ := login(t, s, "a@example.test")
	b, bID := login(t, s, "b@example.test")
	create := func(token string) string {
		return payload(t, request(t, s, "POST", "/api/v2/bots", token, `{"name":"Private"}`), 201)["id"].(string)
	}
	bot := create(a)
	other := create(b)
	path := "/api/v2/bots/" + bot
	if _, err := s.db.Exec(`INSERT INTO cabinet_orders(id,bot_id,tg_user_id,username,answers) VALUES ('order-a',$1,123,'private_buyer','[]')`, bot); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, suffix, body string }{
		{"GET", "", ""}, {"GET", "/survey", ""}, {"GET", "/statistics", ""}, {"GET", "/orders", ""},
		{"GET", "/orders/order-a", ""}, {"GET", "/share", ""}, {"GET", "/connection", ""},
		{"PATCH", "", `{"name":"changed"}`}, {"PATCH", "", `{"notify_new_orders":true}`},
		{"PUT", "/survey", `{"greeting":"Hi","questions":[{"id":"q","text":"?"}]}`},
		{"POST", "/publish", ""}, {"POST", "/pause", ""}, {"POST", "/connection", `{"username":"flowers_demo_bot"}`},
		{"PATCH", "/orders/order-a/status", `{"status":"done"}`}, {"DELETE", "", ""},
	} {
		t.Run(tc.method+tc.suffix, func(t *testing.T) {
			for _, test := range []struct {
				token  string
				status int
			}{{"", 401}, {b, 404}} {
				response := request(t, s, tc.method, path+tc.suffix, test.token, tc.body, "If-Match", "1", "Cookie", "session="+a, "Origin", "https://other.example.test")
				data := payload(t, response, test.status)
				if len(data) != 1 || data["error"] == nil || strings.Contains(response.Body.String(), "private_buyer") {
					t.Fatal("unexpected response to non-owner")
				}
			}
		})
	}
	for _, suffix := range []string{"", "/status"} {
		method, body := "GET", ""
		if suffix != "" {
			method, body = "PATCH", `{"status":"done"}`
		}
		payload(t, request(t, s, method, "/api/v2/bots/"+other+"/orders/order-a"+suffix, b, body), 404)
	}
	payload(t, request(t, s, "POST", "/api/v2/bots", a, fmt.Sprintf(`{"name":"test","seller_id":%q}`, bID)), 400)
	current := payload(t, request(t, s, "GET", path, a, ""), 200)
	if current["name"] != "Private" || current["revision"] != float64(1) || current["status"] != "draft" || current["notify_new_orders"] != false {
		t.Fatalf("bot changed: %+v", current)
	}
	if order := payload(t, request(t, s, "GET", path+"/orders/order-a", a, ""), 200); order["status"] != "new" {
		t.Fatal("order changed")
	}
	if _, err := s.db.Exec("UPDATE cabinet_sessions SET expires_at=now() WHERE user_id=$1", bID); err != nil {
		t.Fatal(err)
	}
	payload(t, request(t, s, "DELETE", "/api/v2/bots/"+other, b, ""), 401)
}

func TestEmailAndCodeBoundaries(t *testing.T) {
	s := testServer(t)
	sent := 0
	var code string
	s.sendCode = func(_ context.Context, _ string, value string, _ string) error { sent++; code = value; return nil }
	challenge := func(email string, status int) map[string]any {
		return payload(t, request(t, s, "POST", "/api/v2/auth/challenges", "", fmt.Sprintf(`{"email":%q}`, email)), status)
	}
	for _, mail := range []string{"", "broken", "User <u@example.test>", strings.Repeat("x", 242) + "@example.test"} {
		challenge(mail, 400)
	}
	if sent != 0 {
		t.Fatal("invalid address reached mailer")
	}
	ch := challenge(" Alice@Example.test ", 202)
	challenge("alice@example.test", 429)
	if sent != 1 {
		t.Fatal("duplicate mail")
	}
	verify := func(id any, code string, status int) {
		payload(t, request(t, s, "POST", "/api/v2/auth/sessions", "", fmt.Sprintf(`{"challenge_id":%q,"code":%q}`, id, code)), status)
	}
	for i := 0; i < 5; i++ {
		verify(ch["challenge_id"], "invalid", 401)
	}
	verify(ch["challenge_id"], code, 401)
	ch = challenge("expired@example.test", 202)
	if _, err := s.db.Exec("UPDATE cabinet_challenges SET expires_at=now()-interval '1 second' WHERE id=$1", ch["challenge_id"]); err != nil {
		t.Fatal(err)
	}
	verify(ch["challenge_id"], code, 401)
	var users int
	if err := s.db.QueryRow("SELECT count(*) FROM cabinet_users").Scan(&users); err != nil || users != 0 {
		t.Fatalf("unexpected users: %d %v", users, err)
	}
}
