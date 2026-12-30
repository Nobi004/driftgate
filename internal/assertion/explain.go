package assertion

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// A failure message is shown in logs, reports and pull request comments. It may
// quote the suite, which the reader already has. It never quotes the answer:
// only facts about it, such as its length or where it stopped being JSON.

// maxShown bounds one value from the suite in a message.
const maxShown = 200

// failed builds the result of a failed check.
func failed(name, expected, answer string) AssertionResult {
	fact := "the answer is empty"
	if n := utf8.RuneCountInString(answer); n == 1 {
		fact = "answer: 1 character"
	} else if n > 1 {
		fact = fmt.Sprintf("answer: %d characters", n)
	}
	return AssertionResult{
		Message: fmt.Sprintf("%s assertion failed: %s (%s)", name, expected, fact),
		Code:    "assertion_failed",
	}
}

func shorten(value string) string {
	runes := []rune(value)
	if len(runes) <= maxShown {
		return value
	}
	return string(runes[:maxShown]) + "..."
}

func quoted(values ...string) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = fmt.Sprintf("%q", value)
	}
	return shorten(strings.Join(parts, ", "))
}

// expectation words what the suite asked of the answer.
func expectation(negate bool, verb, value string) string {
	if negate {
		return "expected the answer not to " + verb + " " + value
	}
	return "expected the answer to " + verb + " " + value
}

// whyNotJSON says what stops the answer being one JSON value. The position is
// reported, the text there is not.
func whyNotJSON(answer string) string {
	if strings.HasPrefix(strings.TrimSpace(answer), "```") {
		return "expected one JSON value, but it is wrapped in a code fence"
	}
	var syntax *json.SyntaxError
	if err := json.Unmarshal([]byte(answer), new(any)); errors.As(err, &syntax) {
		return fmt.Sprintf("expected one JSON value, but it is not valid at byte %d", syntax.Offset)
	}
	return "expected one JSON value, but it has a repeated key or more than one value"
}

// schemaNames collects the property names a schema declares. Only these may
// appear in a path, because any other key was chosen by the model.
func schemaNames(node any, names map[string]bool) {
	switch typed := node.(type) {
	case map[string]any:
		if properties, ok := typed["properties"].(map[string]any); ok {
			for name := range properties {
				names[name] = true
			}
		}
		for _, child := range typed {
			schemaNames(child, names)
		}
	case []any:
		for _, child := range typed {
			schemaNames(child, names)
		}
	}
}

// schemaProblems describes where a value breaks its schema, at most three.
func schemaProblems(err error, names map[string]bool) string {
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return "expected the answer to satisfy the schema"
	}
	var problems []string
	var walk func(*jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) > 0 {
			for _, cause := range e.Causes {
				walk(cause)
			}
			return
		}
		problem := "at " + safePath(e.InstanceLocation, names) + ": " + schemaProblem(e.ErrorKind)
		if !slices.Contains(problems, problem) {
			problems = append(problems, problem)
		}
	}
	walk(invalid)
	slices.Sort(problems)
	if len(problems) > 3 {
		problems = append(problems[:3], fmt.Sprintf("and %d more", len(problems)-3))
	}
	return "the answer breaks the schema " + strings.Join(problems, "; ")
}

func safePath(location []string, names map[string]bool) string {
	if len(location) == 0 {
		return "the top level"
	}
	var path strings.Builder
	for _, part := range location {
		isIndex := len(part) <= 4 && strings.Trim(part, "0123456789") == ""
		if !isIndex && !names[part] {
			part = "*"
		}
		path.WriteString("/" + part)
	}
	return path.String()
}

func schemaProblem(problem jsonschema.ErrorKind) string {
	switch typed := problem.(type) {
	case *kind.Required:
		return "missing " + quoted(typed.Missing...)
	case *kind.Type:
		return "want " + strings.Join(typed.Want, " or ") + ", got " + typed.Got
	}
	if path := problem.KeywordPath(); len(path) > 0 {
		return "fails " + path[len(path)-1]
	}
	return "not allowed"
}
