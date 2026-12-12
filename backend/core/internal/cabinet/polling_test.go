package cabinet

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPollingDispatchAndOffset(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	processed := false
	s := New(nil, Config{})
	s.http = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		result := "true"
		if strings.HasSuffix(r.URL.Path, "/getUpdates") {
			var body struct {
				Offset int64 `json:"offset"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			calls++
			if calls == 1 {
				if body.Offset != 0 {
					t.Fatal("unexpected initial offset")
				}
				result = `[{"update_id":42,"message":{"text":"hello"}}]`
			} else {
				if body.Offset != 43 || !processed {
					t.Fatal("offset advanced before successful processing")
				}
				cancel()
				result = "[]"
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":` + result + `}`)), Header: make(http.Header)}, nil
	})}
	handle := func(_ http.ResponseWriter, r *http.Request, _ User) error {
		if r.PathValue("bot_id") != "test-bot" || r.Header.Get("X-Telegram-Bot-Api-Secret-Token") != "secret" {
			t.Fatal("missing trusted internal routing")
		}
		processed = true
		return nil
	}
	s.poll(ctx, "token", "test-bot", "secret", handle, []string{"message"})
	if calls != 2 || !processed {
		t.Fatal("polling did not dispatch")
	}
}
