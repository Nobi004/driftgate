package assertion

import (
	"strings"
	"testing"
)

// TestFailureMessagesExplainWithoutQuotingTheAnswer checks that each message
// names what the suite expected, and never repeats what the model said.
func TestFailureMessagesExplainWithoutQuotingTheAnswer(t *testing.T) {
	schema := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"team", "priority"},
		"properties": map[string]any{
			"team":     map[string]any{"type": "string", "enum": []any{"sales", "billing"}},
			"priority": map[string]any{"type": "integer"},
			"tags":     map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
		},
	}
	cases := []struct {
		name   string
		cfg    Config
		answer string
		want   []string
	}{
		{"contains", Config{Type: "contains", Value: "billing"}, "LEAK", []string{`to contain "billing"`, "4 characters"}},
		{"not contains", Config{Type: "contains", Value: "LE", Negate: true}, "LEAK", []string{`not to contain "LE"`}},
		{"equals", Config{Type: "equals", Value: "yes"}, "LEAK\n", []string{`equal "yes"`, "5 characters"}},
		{"regex", Config{Type: "regex", Value: `^\d+$`}, "LEAK", []string{`match /^\d+$/`}},
		{"one of", Config{Type: "one_of", Values: []string{"a", "b"}}, "LEAK", []string{`one of "a", "b"`}},
		{"empty answer", Config{Type: "contains", Value: "x"}, "", []string{"the answer is empty"}},
		{"not json", Config{Type: "is_json"}, `{"LEAK":`, []string{"one JSON value"}},
		{"code fence", Config{Type: "is_json"}, "```json\n{\"LEAK\":1}\n```", []string{"code fence"}},
		{"duplicate key", Config{Type: "is_json"}, `{"LEAK":1,"LEAK":2}`, []string{"one JSON value"}},
		{"not is_json", Config{Type: "is_json", Negate: true}, `{"LEAK":1}`, []string{"not to be JSON"}},
		{"schema not json", Config{Type: "json_schema", Schema: schema}, "LEAK", []string{"one JSON value"}},
		{"schema missing field", Config{Type: "json_schema", Schema: schema}, `{"team":"sales"}`, []string{`missing "priority"`}},
		{"schema wrong type", Config{Type: "json_schema", Schema: schema}, `{"team":"sales","priority":"LEAK"}`, []string{"/priority", "integer", "string"}},
		{"schema wrong value", Config{Type: "json_schema", Schema: schema}, `{"team":"LEAK","priority":1}`, []string{"/team", "enum"}},
		{"schema extra field", Config{Type: "json_schema", Schema: schema}, `{"team":"sales","priority":1,"LEAK":1}`, []string{"additionalProperties"}},
		{"schema key chosen by the model", Config{Type: "json_schema", Schema: schema}, `{"team":"sales","priority":1,"tags":{"LEAK":2}}`, []string{"/tags/*"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, err := Compile(tc.cfg)
			if err != nil {
				t.Fatal(err)
			}
			got := a.Assert(tc.answer)
			if got.Passed {
				t.Fatal("assertion passed")
			}
			for _, want := range tc.want {
				if !strings.Contains(got.Message, want) {
					t.Errorf("message %q does not contain %q", got.Message, want)
				}
			}
			if strings.Contains(got.Message, "LEAK") {
				t.Errorf("message repeats the answer: %q", got.Message)
			}
		})
	}
}

// TestFailureMessagesShortenLongExpectations keeps a comment readable.
func TestFailureMessagesShortenLongExpectations(t *testing.T) {
	a, err := Compile(Config{Type: "contains", Value: strings.Repeat("é", 500)})
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Assert("x").Message; len([]rune(got)) > 320 || !strings.Contains(got, "...") {
		t.Errorf("message was not shortened: %d characters", len([]rune(got)))
	}
}
