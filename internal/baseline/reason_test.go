package baseline

import (
	"strings"
	"testing"

	"github.com/nobi004/driftgate/internal/result"
)

// TestCompareSaysWhyACaseFailed checks that the comparison carries the reason,
// because the pull request comment shows only the comparison.
func TestCompareSaysWhyACaseFailed(t *testing.T) {
	base := servedRun(t, "model-a")
	base.Kind = result.KindBaseline
	candidate := servedRun(t, "model-a")
	sample := &candidate.Cases[0].Samples[0]
	sample.Status = result.StatusFail
	sample.Assertions[0].Passed = false
	sample.Error = result.Error(result.ErrorAssertion, "the reason it failed")

	got, err := Compare(base, candidate, CompareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Differences) != 1 || !strings.Contains(got.Differences[0].Message, "the reason it failed") {
		t.Errorf("differences = %+v", got.Differences)
	}
}
