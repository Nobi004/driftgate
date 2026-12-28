package report

import (
	"bytes"
	"encoding/xml"
	"errors"
	"testing"

	"github.com/nobi004/driftgate/internal/config"
	"github.com/nobi004/driftgate/internal/result"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestExports(t *testing.T) {
	r := result.NewRunArtifact(&config.ResolvedSuite{SuiteID: "suite", Provider: "http", Repeat: 1, Tests: []config.ResolvedTest{{ID: "one", Name: "one", RenderedPrompt: "hello"}}}, "test")
	r.Cases[0].Samples = []result.SampleResult{{Index: 1, Status: result.StatusPass, Attempts: 1}}
	r.Selection.SkippedIDs = []string{"skip-me"}
	r.Finish()
	if err := WriteMarkdown(failingWriter{}, r); err == nil {
		t.Fatal("write failure ignored")
	}
	var out bytes.Buffer
	if err := WriteJUnit(&out, r); err != nil {
		t.Fatal(err)
	}
	var suite junitTestSuite
	if err := xml.Unmarshal(out.Bytes(), &suite); err != nil {
		t.Fatal(err)
	}
	if suite.Tests != 2 || suite.Skipped != 1 || len(suite.TestCases) != 2 || suite.TestCases[1].Skipped == nil {
		t.Fatalf("inconsistent skipped report: %+v", suite)
	}
}
