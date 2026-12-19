package coreapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNoFalseConfirmationOrAutomaticRetry(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"cancel", 0, ""}, {"bad request", 400, "private"}, {"unavailable", 503, "private"}, {"redirect", 307, ""},
		{"wrong status", 200, `{"id":2}`}, {"missing id", 201, "{}"}, {"trailing", 201, `{"id":1}{}`}, {"limit", 201, strings.Repeat(" ", 1<<20) + `{"id":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New("http://core.test")
			calls := 0
			c.http.Transport = fakeTransport(func(*http.Request) (*http.Response, error) {
				calls++
				if tc.code == 0 {
					return nil, context.DeadlineExceeded
				}
				return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.body)), Header: http.Header{"Location": {"http://core.test/other"}}}, nil
			})
			o, err := c.CreateOrder(context.Background(), Order{})
			if calls != 1 || err == nil || o.ID != 0 || strings.Contains(err.Error(), "private") {
				t.Fatalf("calls=%d result=%v error=%v", calls, o, err)
			}
			if tc.code == 0 && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
			if tc.code >= 300 {
				var status *StatusError
				if !errors.As(err, &status) || status.Code != tc.code {
					t.Fatal(err)
				}
			}
		})
	}
}
