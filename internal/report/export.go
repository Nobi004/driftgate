package report

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/nobi004/driftgate/internal/result"
)

func WriteMarkdown(output io.Writer, run *result.RunArtifact) error {
	if err := result.ValidateRunArtifact(run); err != nil {
		return err
	}
	w := &bytes.Buffer{}
	fmt.Fprintf(w, "# DriftGate Run %s\n\n", run.RunID)
	fmt.Fprintf(w, "- Suite: `%s`\n", run.SuiteID)
	fmt.Fprintf(w, "- Verdict: `%s`\n", verdictText(run.Verdict.Passed))
	fmt.Fprintf(w, "- Cases: %d passed, %d failed, %d errored, %d canceled\n", run.Summary.Passed, run.Summary.Failed, run.Summary.Errored, run.Summary.Canceled)
	fmt.Fprintf(w, "- Samples: %d across %d attempt(s)\n\n", run.Summary.Samples, run.Summary.Attempts)

	fmt.Fprintln(w, "| Case | Status | Pass rate | Samples | Duration | Error |")
	fmt.Fprintln(w, "| --- | --- | ---: | ---: | ---: | --- |")
	for _, c := range run.Cases {
		passRate := "-"
		if c.PassRate != nil {
			passRate = fmt.Sprintf("%.0f%%", *c.PassRate*100)
		}
		errText := ""
		if c.Error != nil {
			errText = c.Error.Code
			if c.Error.Message != "" {
				errText += ": " + c.Error.Message
			}
		}
		fmt.Fprintf(
			w,
			"| `%s` | `%s` | %s | %d | %.2fs | %s |\n",
			escapeMarkdownCell(c.ID),
			c.Status,
			passRate,
			len(c.Samples),
			float64(c.DurationMS)/1000,
			escapeMarkdownCell(errText),
		)
	}
	_, err := output.Write(w.Bytes())
	return err
}

func WriteJUnit(w io.Writer, run *result.RunArtifact) error {
	if err := result.ValidateRunArtifact(run); err != nil {
		return err
	}
	suite := junitTestSuite{
		Name:      run.SuiteID,
		Tests:     len(run.Cases),
		Failures:  run.Summary.Failed,
		Errors:    run.Summary.Errored + run.Summary.Canceled,
		Skipped:   run.Summary.Skipped,
		Time:      seconds(run.Summary.DurationMS),
		Timestamp: run.CreatedAt.Format(time.RFC3339),
	}
	for _, c := range run.Cases {
		testcase := junitTestCase{
			Classname: run.SuiteID,
			Name:      c.ID,
			Time:      seconds(c.DurationMS),
		}
		switch c.Status {
		case result.StatusFail:
			testcase.Failure = &junitProblem{Type: codeOrStatus(c), Message: messageOrStatus(c)}
		case result.StatusError, result.StatusCanceled:
			testcase.Error = &junitProblem{Type: codeOrStatus(c), Message: messageOrStatus(c)}
		case result.StatusSkipped:
			testcase.Skipped = &junitSkipped{Message: "skipped"}
		}
		suite.TestCases = append(suite.TestCases, testcase)
	}
	for _, id := range run.Selection.SkippedIDs {
		suite.TestCases = append(suite.TestCases, junitTestCase{Classname: run.SuiteID, Name: id, Time: "0.000", Skipped: &junitSkipped{Message: "skipped"}})
	}
	suite.Tests = len(suite.TestCases)

	_, _ = io.WriteString(w, xml.Header)
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	return enc.Encode(suite)
}

func verdictText(passed bool) string {
	if passed {
		return "pass"
	}
	return "fail"
}

func escapeMarkdownCell(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "|", `\|`)
	value = strings.ReplaceAll(value, "\r\n", "<br>")
	value = strings.ReplaceAll(value, "\n", "<br>")
	return value
}

func seconds(ms int64) string {
	return fmt.Sprintf("%.3f", float64(ms)/1000)
}

func codeOrStatus(c result.CaseResult) string {
	if c.Error != nil && c.Error.Code != "" {
		return c.Error.Code
	}
	return c.Status
}

func messageOrStatus(c result.CaseResult) string {
	if c.Error != nil && c.Error.Message != "" {
		return c.Error.Message
	}
	return c.Status
}

type junitTestSuite struct {
	XMLName   xml.Name        `xml:"testsuite"`
	Name      string          `xml:"name,attr"`
	Tests     int             `xml:"tests,attr"`
	Failures  int             `xml:"failures,attr"`
	Errors    int             `xml:"errors,attr"`
	Skipped   int             `xml:"skipped,attr"`
	Time      string          `xml:"time,attr"`
	Timestamp string          `xml:"timestamp,attr,omitempty"`
	TestCases []junitTestCase `xml:"testcase"`
}

type junitTestCase struct {
	Classname string        `xml:"classname,attr"`
	Name      string        `xml:"name,attr"`
	Time      string        `xml:"time,attr"`
	Failure   *junitProblem `xml:"failure,omitempty"`
	Error     *junitProblem `xml:"error,omitempty"`
	Skipped   *junitSkipped `xml:"skipped,omitempty"`
}

type junitProblem struct {
	Type    string `xml:"type,attr,omitempty"`
	Message string `xml:"message,attr,omitempty"`
}

type junitSkipped struct {
	Message string `xml:"message,attr,omitempty"`
}
