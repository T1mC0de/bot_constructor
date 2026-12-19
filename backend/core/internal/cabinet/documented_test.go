package cabinet

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"testing"
)

func TestDocumentedSurveyFlow(t *testing.T) {
	doc, err := os.ReadFile("../../../../docs/survey-api.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```json\\r?\\n(.*?)\\r?\\n```").FindAllSubmatch(doc, -1)
	if len(blocks) != 4 {
		t.Fatalf("expected four JSON examples, got %d", len(blocks))
	}
	var examples [4]map[string]any
	for i, block := range blocks {
		if err := json.Unmarshal(block[1], &examples[i]); err != nil {
			t.Fatalf("example %d: %v", i+1, err)
		}
	}
	s := testServer(t)
	token, _ := login(t, s, "guide@example.test")
	bot := payload(t, request(t, s, "POST", "/api/v2/bots", token, string(blocks[0][1])), 201)
	id := bot["id"].(string)
	root := "/api/v2/bots/" + id
	save := func(status int) map[string]any {
		return payload(t, request(t, s, "PUT", root+"/survey", token, string(blocks[1][1]), "If-Match", fmt.Sprint(bot["revision"])), status)
	}
	if !reflect.DeepEqual(save(200), examples[1]) {
		t.Fatal("survey differs from example")
	}
	save(409)
	order := examples[2]
	answers, err := json.Marshal(order["answers"])
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.Exec(`INSERT INTO cabinet_orders(id,bot_id,received_at,tg_user_id,username,answers)
 VALUES($1,$2,$3,$4,$5,$6)`, order["id"], id, order["received_at"], order["tg_user_id"], order["username"], string(answers))
	if err != nil {
		t.Fatal(err)
	}
	list := func() map[string]any {
		return payload(t, request(t, s, "GET", root+"/orders?status=new&limit=20", token, ""), 200)
	}
	page := list()
	if !reflect.DeepEqual(page["items"], []any{order}) || page["next_cursor"] != "" {
		t.Fatalf("unexpected page: %v", page)
	}
	path := root + "/orders/" + order["id"].(string)
	if got := payload(t, request(t, s, "GET", path, token, ""), 200); !reflect.DeepEqual(got, order) {
		t.Fatalf("unexpected order: %v", got)
	}
	updated := payload(t, request(t, s, "PATCH", path+"/status", token, string(blocks[3][1])), 200)
	order["status"] = examples[3]["status"]
	if !reflect.DeepEqual(updated, order) || len(list()["items"].([]any)) != 0 {
		t.Fatal("status update or filter failed")
	}
}
