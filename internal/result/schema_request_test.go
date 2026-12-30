package result

import "testing"

// TestRunSchemaAcceptsARequestHash covers a suite with a request block, and an
// incomplete answer.
func TestRunSchemaAcceptsARequestHash(t *testing.T) {
	run := sampleRun("groq", "openai/gpt-oss-20b")
	run.Target.RequestHash = "request"
	run.Cases[0].Samples[0].StopReason = "cut_off"
	validateAgainst(t, loadSchema(t, "run.schema.json"), "run artifact with a request block", run)
}
