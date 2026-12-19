package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSurveyTextBoundaries(t *testing.T) {
	for _, tc := range []struct {
		field string
		limit int
		set   func(*Survey, string)
	}{
		{"greeting", 500, func(s *Survey, v string) { s.Greeting = v }},
		{"questions[0].text", 300, func(s *Survey, v string) { s.Questions[0].Text = v }},
		{"questions[0].options", 100, func(s *Survey, v string) { s.Questions[0].Options = []string{v} }},
	} {
		t.Run(tc.field, func(t *testing.T) {
			for _, item := range []struct {
				value string
				ok    bool
			}{
				{"", false}, {" \u200b\u2800\ufeff\n", false}, {"a\x00b", false}, {"🌷", true}, {"👩‍💻", true},
				{" " + strings.Repeat("🌷", tc.limit) + "\n", true}, {strings.Repeat("🌷", tc.limit+1), false},
			} {
				s := Survey{Greeting: "Hi", Questions: []Question{{ID: "q", Text: "?"}}}
				tc.set(&s, item.value)
				data, err := json.Marshal(s)
				if err != nil {
					t.Fatal(err)
				}
				_, issues := ParseSurvey(data)
				if item.ok && len(issues) != 0 || !item.ok && (len(issues) != 1 || issues[0].Field != tc.field) {
					t.Fatalf("%.25q: %v", item.value, issues)
				}
			}
		})
	}
}

func TestSurveyEncodingAndOptionCount(t *testing.T) {
	if _, issues := ParseSurvey([]byte("{\"greeting\":\"\xff\",\"questions\":[{\"id\":\"a\",\"text\":\"?\"}]}")); len(issues) == 0 {
		t.Fatal("invalid UTF-8 accepted")
	}
	for _, n := range []int{0, 1, 10, 11} {
		q := Question{ID: "q", Text: "?"}
		for i := 0; i < n; i++ {
			q.Options = append(q.Options, string(rune('а'+i)))
		}
		s := Survey{Greeting: "Hi", Questions: []Question{q}}
		if got := s.Validate(); (len(got) == 0) != (n <= 10) {
			t.Fatalf("%d options: %v", n, got)
		}
	}
}
