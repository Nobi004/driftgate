package assertion

import "testing"

func TestEqualsAssertion(t *testing.T) {
	a, err := Compile(Config{Type: "equals", Value: "exact"})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !a.Assert("exact").Passed {
		t.Fatal("expected exact value to pass")
	}
	if a.Assert(" exact").Passed {
		t.Fatal("expected different value to fail")
	}
}

func TestRegexAssertion(t *testing.T) {
	a, err := Compile(Config{Type: "regex", Value: `^INV-\d+$`})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !a.Assert("INV-123").Passed {
		t.Fatal("expected regex match")
	}
	if a.Assert("abc INV-123").Passed {
		t.Fatal("expected anchored regex to fail")
	}
}

func TestInvalidRegexFailsCompile(t *testing.T) {
	_, err := Compile(Config{Type: "regex", Value: "["})
	if err == nil {
		t.Fatal("expected invalid regex to fail")
	}
}

func TestIsJSONAssertion(t *testing.T) {
	a, err := Compile(Config{Type: "is_json"})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !a.Assert(`{"ok": true}`).Passed {
		t.Fatal("expected object JSON to pass")
	}
	if !a.Assert(`42`).Passed {
		t.Fatal("expected scalar JSON to pass")
	}
	if a.Assert(`{"ok": true} trailing`).Passed {
		t.Fatal("expected trailing text to fail")
	}
	if a.Assert("```json\n{}\n```").Passed {
		t.Fatal("expected fenced JSON to fail")
	}
	if a.Assert(`{"x": 1, "x": 2}`).Passed {
		t.Fatal("expected duplicate key to fail")
	}
}

func TestOneOfAssertion(t *testing.T) {
	a, err := Compile(Config{Type: "one_of", Values: []string{"billing", "support"}})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !a.Assert("billing").Passed {
		t.Fatal("expected allowed value")
	}
	if a.Assert("Billing").Passed {
		t.Fatal("one_of should be exact")
	}
}

func TestOneOfRejectsDuplicates(t *testing.T) {
	_, err := Compile(Config{Type: "one_of", Values: []string{"a", "a"}})
	if err == nil {
		t.Fatal("expected duplicate values to fail")
	}
}

func TestJSONSchemaAssertion(t *testing.T) {
	a, err := Compile(Config{
		Type: "json_schema",
		Schema: map[string]any{
			"type":     "object",
			"required": []any{"category"},
			"properties": map[string]any{
				"category": map[string]any{"const": "billing"},
			},
		},
	})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if !a.Assert(`{"category":"billing"}`).Passed {
		t.Fatal("expected valid schema instance")
	}
	if a.Assert(`{"category":"sales"}`).Passed {
		t.Fatal("expected schema mismatch")
	}
}

func TestJSONSchemaRejectsExternalRef(t *testing.T) {
	_, err := Compile(Config{
		Type: "json_schema",
		Schema: map[string]any{
			"$ref": "https://example.com/schema.json",
		},
	})
	if err == nil {
		t.Fatal("expected external ref to fail")
	}
}
