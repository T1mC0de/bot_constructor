package cabinet

import (
	"testing"
)

func TestSessionLifecycle(t *testing.T) {
	s := testServer(t)
	token, id := login(t, s, "session@example.test")
	var valid bool
	err := s.db.QueryRow("SELECT digest=$1 AND expires_at BETWEEN now()+interval '6 days 23 hours' AND now()+interval '7 days 1 hour' FROM cabinet_sessions WHERE user_id=$2", digest(token), id).Scan(&valid)
	if err != nil || !valid {
		t.Fatalf("invalid session storage or TTL: %v", err)
	}
	// A second device should not be logged out with the first.
	second := secret()
	if _, err := s.db.Exec("INSERT INTO cabinet_sessions VALUES ($1,$2,now()+interval '1 day')", digest(second), id); err != nil {
		t.Fatal(err)
	}
	const me = "/api/v2/me"
	payload(t, request(t, s, "GET", me, "", "", "Cookie", "session="+token), 401)
	payload(t, request(t, s, "GET", me, token, ""), 200)
	payload(t, request(t, s, "DELETE", "/api/v2/auth/session", token, ""), 204)
	payload(t, request(t, s, "GET", me, token, ""), 401)
	payload(t, request(t, s, "GET", me, second, ""), 200)
	if _, err := s.db.Exec("UPDATE cabinet_sessions SET expires_at=now() WHERE digest=$1", digest(second)); err != nil {
		t.Fatal(err)
	}
	payload(t, request(t, s, "GET", me, second, ""), 401)
}
