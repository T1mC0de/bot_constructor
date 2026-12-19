package dialog

import (
	"context"
	"slices"
	"testing"

	"github.com/T1mC0de/bot_constructor/backend/bot/internal/coreapi"
	"github.com/T1mC0de/bot_constructor/backend/bot/internal/session"
)

func TestIndependentSnapshotsAcrossRestart(t *testing.T) {
	ctx := context.Background()
	b := &fakeBackend{survey: coreapi.Survey{Greeting: "Hi", Questions: []coreapi.Question{
		{ID: "q", Text: "Цвет?", Options: []string{"Белый"}}, {ID: "day", Text: "Дата?"},
	}}}
	d := New(b, session.NewMemory())
	send := func(id int64, text string, want ...string) {
		t.Helper()
		got := d.Handle(ctx, Message{ChatID: id, UserID: id, Text: text})
		if !slices.Equal(got, want) {
			t.Fatalf("chat %d: %v, want %v", id, got, want)
		}
	}
	send(1, "/start", "Hi", "Цвет?")
	send(2, "/start", "Hi", "Цвет?")
	send(2, "Красный", "Дата?")
	b.survey.Questions[0].Text = "Размер?"
	b.survey.Questions[0].Options[0] = "XL"
	d.Options(ctx, 1)[0] = "changed"
	if !slices.Equal(d.Options(ctx, 1), []string{"Белый"}) {
		t.Fatal("shared keyboard")
	}
	send(2, "/start", "Hi", "Размер?")
	send(1, "Белый", "Дата?")
	send(2, "XL", "Дата?")
	if len(b.orders) != 0 {
		t.Fatal("premature save")
	}
	send(2, "Сегодня", "Заявка №1 отправлена")
	send(1, "Завтра", "Заявка №2 отправлена")
	send(1, "Завтра", TextPressStart)
	if len(b.orders) != 2 || b.orders[0].TelegramUserID != 2 || b.orders[1].TelegramUserID != 1 ||
		b.orders[0].Answers[0].Answer != "XL" || b.orders[1].Answers[0].QuestionText != "Цвет?" {
		t.Fatalf("orders: %+v", b.orders)
	}
}

func TestInvalidDialogState(t *testing.T) {
	c := newChat(t)
	c.send("/start", cakeSurvey.Greeting, "На какую дату?")
	c.backend.survey = coreapi.Survey{}
	c.send("/start", TextNoSurvey)
	c.send("old", TextPressStart)
	stale := session.Session{Survey: cakeSurvey, Answers: make([]coreapi.Answer, len(cakeSurvey.Questions))}
	if err := c.dialog.sessions.Save(context.Background(), 7, stale); err != nil {
		t.Fatal(err)
	}
	c.send("extra", TextPressStart)
	if len(c.backend.orders) != 0 {
		t.Fatal("stale order")
	}
}
