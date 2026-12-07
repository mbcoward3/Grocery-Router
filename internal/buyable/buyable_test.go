package buyable_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/mbcoward3/grocery-router/internal/buyable"
)

// fakeClaude answers every request with the given JSON text and records the request body.
func fakeClaude(t *testing.T, answer string, body *map[string]any) *buyable.Claude {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		if err := json.Unmarshal(raw, body); err != nil {
			t.Errorf("request body: %v", err)
		}
		response.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(response).Encode(map[string]any{
			"id": "msg_test", "type": "message", "role": "assistant", "model": buyable.Model,
			"stop_reason": "end_turn", "content": []any{map[string]any{"type": "text", "text": answer}},
			"usage": map[string]any{"input_tokens": 1, "output_tokens": 1},
		})
	}))
	t.Cleanup(server.Close)
	return buyable.NewClaude(option.WithBaseURL(server.URL), option.WithAPIKey("test"))
}

func TestProposeKeepsOnlyRealItemsAndSections(t *testing.T) {
	var body map[string]any
	claude := fakeClaude(t, `{"proposals":[
		{"index":0,"choice":"existing","item_id":1,"new_name":"","section_id":0,"shopping_mode":""},
		{"index":1,"choice":"new","item_id":0,"new_name":"Greek Yogurt","section_id":2,"shopping_mode":"measured"},
		{"index":2,"choice":"new","item_id":0,"new_name":"garlic","section_id":1,"shopping_mode":"counted"},
		{"index":3,"choice":"existing","item_id":99,"new_name":"","section_id":0,"shopping_mode":""},
		{"index":4,"choice":"new","item_id":0,"new_name":"Dill","section_id":42,"shopping_mode":"counted"},
		{"index":5,"choice":"none","item_id":0,"new_name":"","section_id":0,"shopping_mode":""}]}`, &body)
	request := buyable.Request{
		Lines:    []string{"1 tbsp unsalted butter", "1 cup plain Greek yogurt", "2 cloves garlic", "1 egg", "fresh dill", "Serve as you like"},
		Items:    []buyable.Item{{ID: 1, Name: "Unsalted Butter", Section: "Dairy"}, {ID: 3, Name: "Garlic", Section: "Produce"}},
		Sections: []buyable.Section{{ID: 1, Name: "Produce"}, {ID: 2, Name: "Dairy"}},
		Examples: []buyable.Example{{Line: "Mayo", Item: "Mayonnaise"}},
	}
	proposals, err := claude.Propose(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	want := []buyable.Proposal{
		{ItemID: 1},
		{NewName: "Greek Yogurt", NewSectionID: 2, NewShoppingMode: "measured"},
		{ItemID: 3}, // a "new" item named like an existing one is that item
		{},          // an unknown item id proposes nothing
		{},          // an unknown section proposes nothing
		{},
	}
	for index := range want {
		if proposals[index] != want[index] {
			t.Errorf("proposal %d = %+v, want %+v", index, proposals[index], want[index])
		}
	}
	prompt := body["messages"].([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	for _, part := range []string{"1\tUnsalted Butter\tDairy", "2\tDairy", "Mayo\t=> Mayonnaise", "1\t1 cup plain Greek yogurt"} {
		if !strings.Contains(prompt, part) {
			t.Errorf("prompt lacks %q:\n%s", part, prompt)
		}
	}
	if body["model"] != buyable.Model || body["output_config"].(map[string]any)["format"] == nil {
		t.Errorf("request = %v", body)
	}
}

func TestProposeFailsOnUnreadableAnswer(t *testing.T) {
	var body map[string]any
	claude := fakeClaude(t, `not json`, &body)
	if _, err := claude.Propose(context.Background(), buyable.Request{Lines: []string{"1 egg"}}); err == nil {
		t.Fatal("want an error")
	}
}
