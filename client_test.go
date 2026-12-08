package decision

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDecide(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/decisions" || r.Method != http.MethodPost {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != "test-key" {
			t.Errorf("missing api key header")
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		io.WriteString(w, `{
		  "answers": {
		    "is_damaged": {"type":"noul","noul":0.93,"confidence":0.93},
		    "queue": {"type":"choice","choice":"returns","probabilities":{"returns":0.8,"billing":0.1,"other":0.1},"confidence":0.8},
		    "urgency": {"type":"score","score":1.6,"legend":{"0":"low","1":"medium","2":"high"},"probabilities":{"0":0.1,"1":0.2,"2":0.7},"confidence":0.7}
		  },
		  "usage": {"total_input_tokens":42,"input_tokens_by_modality":[{"modality":"text","tokens":42}],"total_output_tokens":0,"total_tokens":42}
		}`)
	}))
	defer srv.Close()

	c, err := NewClient(WithAPIKey("test-key"), WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Decide(context.Background(), Request{
		Input: []Content{Text("The mug arrived cracked.")},
		Questions: map[string]Question{
			"is_damaged": YesNo("Did the item arrive damaged?"),
			"queue":      Choice("Which queue?", map[string]string{"returns": "", "billing": "", "other": ""}),
			"urgency":    Score("How urgent?", "low", "medium", "high"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got["model"] != DefaultModel {
		t.Errorf("model = %v", got["model"])
	}
	in := got["input"].([]any)[0].(map[string]any)
	if in["type"] != "text" || in["text"] != "The mug arrived cracked." {
		t.Errorf("input = %v", in)
	}
	qs := got["questions"].(map[string]any)
	if qs["is_damaged"].(map[string]any)["type"] != "noul" {
		t.Errorf("yes/no type wrong: %v", qs["is_damaged"])
	}
	if _, ok := qs["is_damaged"].(map[string]any)["criteria"]; ok {
		t.Errorf("yes/no without criteria should omit the field")
	}
	if !resp.Answers["is_damaged"].Yes() || resp.Answers["is_damaged"].Prob() != 0.93 {
		t.Errorf("yes/no answer = %+v", resp.Answers["is_damaged"])
	}
	if resp.Answers["queue"].Choice != "returns" {
		t.Errorf("choice = %+v", resp.Answers["queue"])
	}
	if resp.Answers["urgency"].Value() != 1.6 || resp.Answers["urgency"].Legend["2"] != "high" {
		t.Errorf("score = %+v", resp.Answers["urgency"])
	}
	if resp.Usage.TotalInputTokens != 42 {
		t.Errorf("usage = %+v", resp.Usage)
	}
}

func TestSafetyError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		io.WriteString(w, `{"error":{"code":"safety","message":"blocked"}}`)
	}))
	defer srv.Close()
	c, _ := NewClient(WithAPIKey("k"), WithBaseURL(srv.URL))
	_, err := c.Ask(context.Background(), YesNo("x?"), Text("hi"))
	var ae *APIError
	if !errors.As(err, &ae) || !ae.IsSafetyBlock() || ae.StatusCode != 400 {
		t.Fatalf("err = %v", err)
	}
}

func TestValidate(t *testing.T) {
	bad := []Request{
		{Model: "m", Input: []Content{Text("x")}},
		{Model: "m", Input: []Content{Text("x")}, Questions: map[string]Question{"bad key!": YesNo("x")}},
		{Model: "m", Input: []Content{Text("x")}, Questions: map[string]Question{"c": Choice("x", map[string]string{"a": ""})}},
		{Model: "m", Input: []Content{Text("x")}, Questions: map[string]Question{"s": Score("x", "low", "")}},
	}
	for i, r := range bad {
		if r.Validate() == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

func TestNoKey(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("GEMINI_KEY", "")
	if _, err := NewClient(); !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("err = %v", err)
	}
}
