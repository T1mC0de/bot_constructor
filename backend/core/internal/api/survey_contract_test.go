package api

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestSharedSurveyContract(t *testing.T) {
	data, err := os.ReadFile("../../../../frontend/src/test/survey-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name   string
		Survey json.RawMessage
		Fields []string
	}
	if err = json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("invalid cases: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			a := newTestAPI(t)
			r := a.request("PUT", "/api/v1/survey", string(tc.Survey))
			if len(tc.Fields) == 0 {
				if r.Code != 200 {
					t.Fatal(r.Code, r.Body.String())
				}
				return
			}
			if r.Code != 400 {
				t.Fatalf("status %d", r.Code)
			}
			var got []string
			for _, e := range decode[errorResponse](t, r).Details {
				got = append(got, e.Field)
			}
			if !slices.Equal(got, tc.Fields) {
				t.Fatalf("fields %v, want %v", got, tc.Fields)
			}
			if r := a.request("GET", "/api/v1/survey", ""); r.Code != 404 {
				t.Fatal("invalid survey persisted")
			}
		})
	}
}
