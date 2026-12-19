package assertion

import "testing"

func TestJSONRejectsUnmatchedTrailingDelimiters(t *testing.T) {
	for _, output := range []string{`{}]`, `[]{`, `{} garbage`, `{"a":1,"a":2}`} {
		if (IsJSONAssertion{}).Assert(output).Passed {
			t.Errorf("accepted invalid JSON: %s", output)
		}
	}
}
