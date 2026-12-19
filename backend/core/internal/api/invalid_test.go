package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/T1mC0de/bot_constructor/backend/core/internal/model"
	"github.com/T1mC0de/bot_constructor/backend/core/internal/storage"
)

const validOrderJSON = `{"tg_user_id":7,"answers":[{"question_id":"q","question_text":"Цвет?","answer":"Розовый"}]}`

type failingWrites struct {
	storage.Store
	calls int
}

func (s *failingWrites) fail() error { s.calls++; return errors.New("internal detail") }
func (s *failingWrites) CreateOrder(context.Context, model.Order) (model.Order, error) {
	return model.Order{}, s.fail()
}
func (s *failingWrites) SaveSurvey(context.Context, model.Survey) error         { return s.fail() }
func (s *failingWrites) UpdateOrderStatus(context.Context, int64, string) error { return s.fail() }

func TestWriteBoundaries(t *testing.T) {
	for _, route := range []struct {
		method, path, valid string
		invalid             []string
	}{
		{"POST", "/api/v1/orders", validOrderJSON, []string{`{"tg_user_id":7,"answers":[]}`, `{"answers":"oops"}`, strings.Replace(validOrderJSON, "Розовый", " ", 1), strings.Replace(validOrderJSON, "Розовый", strings.Repeat("🌷", 1001), 1), strings.Replace(validOrderJSON, "7", "0", 1)}},
		{"PATCH", "/api/v1/orders/1", `{"status":"done"}`, []string{`{"status":1}`, `{"status":"done","extra":true}`}},
		{"PUT", "/api/v1/survey", validSurvey, []string{`{"questions":1}`, `{"questions":[]}`}},
	} {
		t.Run(route.method, func(t *testing.T) {
			exact := route.valid + strings.Repeat(" ", (1<<20)-len(route.valid))
			check := func(body string, want, calls int) {
				t.Helper()
				store := &failingWrites{}
				rec := httptest.NewRecorder()
				NewHandler(store).ServeHTTP(rec, httptest.NewRequest(route.method, route.path, strings.NewReader(body)))
				if rec.Code != want || store.calls != calls || decode[errorResponse](t, rec).Error == "" || strings.Contains(rec.Body.String(), "internal detail") {
					t.Fatalf("status=%d writes=%d %s", rec.Code, store.calls, rec.Body.String())
				}
			}
			for _, bad := range append(route.invalid, "", "{", "null", route.valid+"{}", exact+" ") {
				check(bad, 400, 0)
			}
			check(exact, 500, 1)
		})
	}
}
