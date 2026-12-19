package dialog

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	"github.com/T1mC0de/bot_constructor/backend/bot/internal/coreapi"
	"github.com/T1mC0de/bot_constructor/backend/bot/internal/session"
)

// Run the documented v1 example through the actual dialog and HTTP client.
func TestGuideCakeOrder(t *testing.T) {
	data, err := os.ReadFile("../../../core/examples/survey_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var survey coreapi.Survey
	if err = json.Unmarshal(data, &survey); err != nil || len(survey.Questions) != 3 {
		t.Fatalf("invalid example: %v", err)
	}
	orders := make(chan coreapi.Order, 2)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/survey", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
	mux.HandleFunc("POST /api/v1/orders", func(w http.ResponseWriter, r *http.Request) {
		var o coreapi.Order
		if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
			w.WriteHeader(400)
			return
		}
		select {
		case orders <- o:
		default:
			t.Error("unexpected repeated submission")
		}
		o.ID = 41
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(o)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := chat{t: t, dialog: New(coreapi.New(server.URL), session.NewMemory())}
	c.send("/start", survey.Greeting, "На какую дату нужен торт?")
	c.send(" 20 декабря ", "Какой вес торта (в килограммах)?")
	c.send("2 кг", "Какие пожелания к оформлению?")
	c.send("Розы", "Заявка №41 отправлена")
	c.send("Ещё", TextPressStart)
	if len(orders) != 1 {
		t.Fatalf("got %d orders, want 1", len(orders))
	}
	got := <-orders
	want := []coreapi.Answer{
		{QuestionID: "date", QuestionText: "На какую дату нужен торт?", Answer: "20 декабря"},
		{QuestionID: "weight", QuestionText: "Какой вес торта (в килограммах)?", Answer: "2 кг"},
		{QuestionID: "design", QuestionText: "Какие пожелания к оформлению?", Answer: "Розы"},
	}
	if got.ID != 0 || !reflect.DeepEqual(got.Answers, want) {
		t.Fatalf("unexpected submission %+v", got)
	}
}
