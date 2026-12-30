package provider

import (
	"net/http"
	"testing"
	"time"
)

// TestParseRetryAfter covers both forms the header may take, and the values
// that must not cause a wait.
func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	cases := []struct {
		value string
		want  time.Duration
	}{
		{value: "2", want: 2 * time.Second},
		{value: " 30 ", want: 30 * time.Second},
		{value: now.Add(10 * time.Second).Format(http.TimeFormat), want: 10 * time.Second},
		{value: now.Add(-time.Minute).Format(http.TimeFormat), want: 0},
		{value: "0", want: 0},
		{value: "-5", want: 0},
		{value: "soon", want: 0},
		{value: "", want: 0},
		// A huge number must stay a long wait, not wrap round to a short one.
		{value: "99999999999999", want: maxParsedRetryAfter},
	}
	for _, tc := range cases {
		if got := parseRetryAfter(tc.value, now); got != tc.want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}
