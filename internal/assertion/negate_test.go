package assertion

import "testing"

// TestNegateIsHonoured checks that negate inverts the outcome of the
// assertion types that support it.
//
// Negate used to be accepted on one_of, is_json and json_schema and then
// ignored, so an assertion passed when the author expected it to fail.
func TestNegateIsHonoured(t *testing.T) {
	t.Run("one_of", func(t *testing.T) {
		a, err := Compile(Config{Type: "one_of", Values: []string{"billing"}, Negate: true})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if a.Assert("billing").Passed {
			t.Error("a negated one_of must fail when the output is an allowed value")
		}
		if !a.Assert("support").Passed {
			t.Error("a negated one_of must pass when the output is not an allowed value")
		}
	})

	t.Run("is_json", func(t *testing.T) {
		a, err := Compile(Config{Type: "is_json", Negate: true})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if a.Assert(`{"ok": true}`).Passed {
			t.Error("a negated is_json must fail for valid JSON")
		}
		if !a.Assert("not json at all").Passed {
			t.Error("a negated is_json must pass for invalid JSON")
		}
	})

	t.Run("json_schema", func(t *testing.T) {
		a, err := Compile(Config{
			Type:   "json_schema",
			Negate: true,
			Schema: map[string]any{
				"type":       "object",
				"required":   []any{"category"},
				"properties": map[string]any{"category": map[string]any{"const": "billing"}},
			},
		})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if a.Assert(`{"category":"billing"}`).Passed {
			t.Error("a negated json_schema must fail when the output satisfies the schema")
		}
		if !a.Assert(`{"category":"sales"}`).Passed {
			t.Error("a negated json_schema must pass when the output does not satisfy the schema")
		}
	})

	t.Run("equals", func(t *testing.T) {
		a, err := Compile(Config{Type: "equals", Value: "hello", Negate: true})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if a.Assert("hello").Passed {
			t.Error("a negated equals must fail when the output matches")
		}
		if !a.Assert("goodbye").Passed {
			t.Error("a negated equals must pass when the output does not match")
		}
	})

	t.Run("regex", func(t *testing.T) {
		a, err := Compile(Config{Type: "regex", Value: `^INV-\d+$`, Negate: true})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if a.Assert("INV-123").Passed {
			t.Error("a negated regex must fail when the output matches")
		}
		if !a.Assert("abc").Passed {
			t.Error("a negated regex must pass when the output does not match")
		}
	})
}

// TestCaseSensitiveIsHonoured checks that case_sensitive is applied.
//
// The default stays case sensitive, so an unset field behaves as it always
// has.
func TestCaseSensitiveIsHonoured(t *testing.T) {
	insensitive := false
	sensitive := true

	t.Run("equals defaults to case sensitive", func(t *testing.T) {
		a, err := Compile(Config{Type: "equals", Value: "Hello"})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if a.Assert("hello").Passed {
			t.Error("equals must be case sensitive by default")
		}
	})

	t.Run("equals case insensitive", func(t *testing.T) {
		a, err := Compile(Config{Type: "equals", Value: "Hello", CaseSensitive: &insensitive})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if !a.Assert("hello").Passed {
			t.Error("equals must ignore case when case_sensitive is false")
		}
	})

	t.Run("one_of case insensitive", func(t *testing.T) {
		a, err := Compile(Config{Type: "one_of", Values: []string{"billing"}, CaseSensitive: &insensitive})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if !a.Assert("Billing").Passed {
			t.Error("one_of must ignore case when case_sensitive is false")
		}
	})

	t.Run("regex case insensitive", func(t *testing.T) {
		a, err := Compile(Config{Type: "regex", Value: `^inv-\d+$`, CaseSensitive: &insensitive})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if !a.Assert("INV-123").Passed {
			t.Error("regex must ignore case when case_sensitive is false")
		}
	})

	t.Run("regex case sensitive", func(t *testing.T) {
		a, err := Compile(Config{Type: "regex", Value: `^inv-\d+$`, CaseSensitive: &sensitive})
		if err != nil {
			t.Fatalf("compile: %v", err)
		}
		if a.Assert("INV-123").Passed {
			t.Error("regex must stay case sensitive when case_sensitive is true")
		}
	})
}

// TestUnsupportedAssertionFieldsAreRejected checks that a field an assertion
// type does not understand is an error rather than a silent no-op.
func TestUnsupportedAssertionFieldsAreRejected(t *testing.T) {
	insensitive := false

	cases := []struct {
		name string
		cfg  Config
	}{
		{"case_sensitive on is_json", Config{Type: "is_json", CaseSensitive: &insensitive}},
		{"case_sensitive on json_schema", Config{Type: "json_schema", CaseSensitive: &insensitive, Schema: map[string]any{"type": "object"}}},
		{"max on contains", Config{Type: "contains", Value: "x", Max: 5}},
		{"max on equals", Config{Type: "equals", Value: "x", Max: 5}},
		{"max on one_of", Config{Type: "one_of", Values: []string{"x"}, Max: 5}},
		{"max on is_json", Config{Type: "is_json", Max: 5}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Compile(tc.cfg); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
