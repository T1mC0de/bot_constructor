package model

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestSharedEmojiOptionLimits(t *testing.T) {
	data, err := os.ReadFile("../../../../frontend/src/test/option-limits.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Length int
		Valid  bool
	}
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("invalid cases: %v", err)
	}
	for _, c := range cases {
		option := " " + strings.Repeat("🌷", c.Length) + " "
		s := Survey{Greeting: "Hi", Questions: []Question{{ID: "q", Text: "?", Options: []string{option}}}}
		errs := s.Validate()
		if (len(errs) == 0) != c.Valid || len(errs) > 0 && errs[0].Field != "questions[0].options" {
			t.Errorf("length %d: %v", c.Length, errs)
		}
	}
}
