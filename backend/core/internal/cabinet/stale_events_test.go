package cabinet

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestUnavailableManagedBotDoesNotBlockNewCreation(t *testing.T) {
	for _, code := range []int{400, 401, 403, 404, 429, 500} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			s := testServer(t)
			token, owner := login(t, s, "owner@example.test")
			if _, err := s.db.Exec("UPDATE cabinet_users SET telegram_id=123 WHERE id=$1", owner); err != nil {
				t.Fatal(err)
			}
			b := payload(t, request(t, s, "POST", "/api/v2/bots", token, `{"name":"Flowers"}`), 201)
			id := b["id"].(string)
			payload(t, request(t, s, "POST", "/api/v2/bots/"+id+"/connection", token, `{"username":"flowers_demo_bot"}`), 201)
			s.http = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				result := `{"ok":true,"result":true}`
				status := 200
				if strings.HasSuffix(r.URL.Path, "getManagedBotToken") {
					if body["user_id"] == float64(111) {
						result = fmt.Sprintf(`{"ok":false,"error_code":%d,"description":"unavailable"}`, code)
						status = code
					} else {
						result = `{"ok":true,"result":"fresh-bot-token"}`
					}
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(result)), Header: make(http.Header)}, nil
			})}
			event := `{"update_id":501,"managed_bot":{"user":{"id":123},"bot":{"id":111,"is_bot":true,"username":"deleted_bot"}}}`
			permanent := code == 400 || code == 403 || code == 404
			expected := 503
			if permanent {
				expected = 200
			}
			payload(t, request(t, s, "POST", "/api/v2/telegram/manager/webhook", "", event, "X-Telegram-Bot-Api-Secret-Token", "manager-secret"), expected)
			var count int
			if err := s.db.QueryRow("SELECT count(*) FROM cabinet_updates WHERE source='manager' AND update_id=501").Scan(&count); err != nil {
				t.Fatal(err)
			}
			if permanent && count != 1 || !permanent && count != 0 {
				t.Fatal("wrong acknowledgement", code, count)
			}
			state := payload(t, request(t, s, "GET", "/api/v2/bots/"+id+"/connection", token, ""), 200)
			if state["status"] != "pending" {
				t.Fatal("pending connection was lost")
			}
			if permanent {
				event = `{"update_id":502,"managed_bot":{"user":{"id":123},"bot":{"id":222,"is_bot":true,"username":"flowers_demo_bot"}}}`
				payload(t, request(t, s, "POST", "/api/v2/telegram/manager/webhook", "", event, "X-Telegram-Bot-Api-Secret-Token", "manager-secret"), 200)
				b = payload(t, request(t, s, "GET", "/api/v2/bots/"+id, token, ""), 200)
				if b["telegram_id"] != float64(222) || b["status"] != "connected" {
					t.Fatal("new creation did not connect", b)
				}
			}
		})
	}
}

func TestRejectedLinkDoesNotBlockManager(t *testing.T) {
	s := testServer(t)
	one, oneID := login(t, s, "one@example.test")
	two, twoID := login(t, s, "two@example.test")
	if _, err := s.db.Exec("UPDATE cabinet_users SET telegram_id=123 WHERE id=$1", oneID); err != nil {
		t.Fatal(err)
	}
	for i, token := range []string{one, two} {
		link := payload(t, request(t, s, "POST", "/api/v2/me/telegram-link", token, ""), 201)
		nonce := strings.Split(link["url"].(string), "start=link_")[1]
		sender := int64(456)
		if token == two {
			sender = 123
		}
		event := fmt.Sprintf(`{"update_id":%d,"message":{"from":{"id":%d},"chat":{"id":%d,"type":"private"},"text":"/start link_%s"}}`, 600+i, sender, sender, nonce)
		payload(t, request(t, s, "POST", "/api/v2/telegram/manager/webhook", "", event, "X-Telegram-Bot-Api-Secret-Token", "manager-secret"), 200)
	}
	var linked int64
	if err := s.db.QueryRow("SELECT telegram_id FROM cabinet_users WHERE id=$1", oneID).Scan(&linked); err != nil || linked != 123 {
		t.Fatal("existing identity was replaced")
	}
	var empty bool
	if err := s.db.QueryRow("SELECT telegram_id IS NULL FROM cabinet_users WHERE id=$1", twoID).Scan(&empty); err != nil || !empty {
		t.Fatal("identity moved to another account")
	}
}
