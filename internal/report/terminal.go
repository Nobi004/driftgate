package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/nobi004/driftgate/internal/result"
)

var (
	passStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	failStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	infoStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("33"))
	tagStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
)

func PrintRun(w io.Writer, run *result.RunArtifact) {
	for _, c := range run.Cases {
		tags := ""
		if len(c.Tags) > 0 {
			tags = tagStyle.Render(fmt.Sprintf(" [%s]", strings.Join(c.Tags, ", ")))
		}

		switch c.Status {
		case result.StatusPass:
			fmt.Fprintf(w, "%s %s%s (%.2fs)\n",
				passStyle.Render("\u2713"), c.Name, tags, float64(c.DurationMS)/1000)
		case result.StatusFail:
			fmt.Fprintf(w, "%s %s%s (%.2fs)\n",
				failStyle.Render("\u2717"), c.Name, tags, float64(c.DurationMS)/1000)
			printError(w, c.Error)
		case result.StatusError:
			fmt.Fprintf(w, "%s %s%s (%.2fs)\n",
				failStyle.Render("\u2717"), c.Name, tags, float64(c.DurationMS)/1000)
			printError(w, c.Error)
		case result.StatusCanceled:
			fmt.Fprintf(w, "%s %s%s (%.2fs)\n",
				failStyle.Render("!"), c.Name, tags, float64(c.DurationMS)/1000)
			printError(w, c.Error)
		default:
			fmt.Fprintf(w, "%s %s%s (%.2fs)\n",
				failStyle.Render("?"), c.Name, tags, float64(c.DurationMS)/1000)
		}
	}

	total := run.Summary.Passed + run.Summary.Failed + run.Summary.Errored + run.Summary.Canceled
	fmt.Fprintf(w, "\n%s %d/%d passed", infoStyle.Render("\u2192"), run.Summary.Passed, total)
	if run.Summary.Errored > 0 {
		fmt.Fprintf(w, ", %d error(s)", run.Summary.Errored)
	}
	if run.Summary.Skipped > 0 {
		fmt.Fprintf(w, ", %d skipped", run.Summary.Skipped)
	}
	fmt.Fprintln(w)
}

func printError(w io.Writer, err *result.ErrorDetail) {
	if err == nil || err.Message == "" {
		return
	}
	if err.Code != "" {
		fmt.Fprintf(w, "  %s: %s\n", failStyle.Render(err.Code), failStyle.Render(err.Message))
		return
	}
	fmt.Fprintf(w, "  %s\n", failStyle.Render(err.Message))
}
