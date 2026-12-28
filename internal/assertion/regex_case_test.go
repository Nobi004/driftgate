package assertion

import "testing"

func TestRegexCaseInsensitive(t *testing.T) {
	cases := []struct {
		name    string
		pattern string
		negate  bool
		output  string
		want    bool
	}{
		{"uppercase pattern matches", "ERROR", false, "an error occurred", true},
		{"mixed case both sides", "Refund ID", false, "REFUND id 7", true},
		{"negated uppercase pattern still blocks", "SECRET", true, "the secret is out", false},
		{"negated uppercase pattern passes when absent", "SECRET", true, "nothing here", true},
		{"non-space class keeps its meaning", `^\S+$`, false, "Billing", true},
		{"non-space class rejects a space", `^\S+$`, false, "two words", false},
		{"non-digit class keeps its meaning", `^\D+$`, false, "42", false},
		{"uppercase range matches lowercase", `^[A-Z]+$`, false, "billing", true},
		{"unicode class keeps its meaning", `^\p{L}+$`, false, "Ärger", true},
		{"mode covers every alternative", "YES|NO", false, "no", true},
	}
	insensitive := false
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, err := Compile(Config{Type: "regex", Value: tc.pattern, CaseSensitive: &insensitive, Negate: tc.negate})
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			if got := a.Assert(tc.output).Passed; got != tc.want {
				t.Errorf("pattern %q on %q passed = %v, want %v", tc.pattern, tc.output, got, tc.want)
			}
		})
	}
}

func TestRegexIsCaseSensitiveByDefault(t *testing.T) {
	a, err := Compile(Config{Type: "regex", Value: "ERROR"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Assert("error").Passed {
		t.Error("the default must stay case sensitive")
	}
}
