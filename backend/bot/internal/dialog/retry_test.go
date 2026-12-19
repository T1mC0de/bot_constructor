package dialog

import (
	"context"
	"github.com/T1mC0de/bot_constructor/backend/bot/internal/coreapi"
	"testing"
)

func TestCoreFailureKeepsLastStep(t *testing.T) {
	for _, tc := range []struct {
		err   error
		reply string
	}{
		{&coreapi.StatusError{Code: 400}, TextRejected},
		{&coreapi.StatusError{Code: 503}, TextSaveFailed},
		{context.DeadlineExceeded, TextSaveFailed},
	} {
		c := newChat(t)
		c.send("/start", cakeSurvey.Greeting, "На какую дату?")
		c.send("23", "Какой вес?")
		c.send("2", "Пожелания к оформлению?")
		c.backend.orderErr = tc.err
		c.send("нет", tc.reply)
		if len(c.backend.orders) != 0 {
			t.Fatal("unexpected save")
		}
		c.backend.orderErr = nil
		c.send("да", "Заявка №1 отправлена")
		if len(c.backend.orders) != 1 || c.backend.orders[0].Answers[2].Answer != "да" {
			t.Fatal(c.backend.orders)
		}
	}
}
