package assertion

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/nobi004/driftgate/internal/jsonutil"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

type AssertionResult struct {
	Passed  bool
	Message string
	Code    string
}

type Assertion interface {
	Assert(actual string) AssertionResult
	Name() string
	Describe() string
}

type Config struct {
	Type          string
	Value         string
	CaseSensitive bool
	Negate        bool
	Schema        any
	SchemaFile    string
	Values        []string
	BaseDir       string
}

func Compile(cfg Config) (Assertion, error) {
	switch cfg.Type {
	case "contains":
		if cfg.Value == "" {
			return nil, fmt.Errorf("contains.value is required")
		}
		return ContainsAssertion{Value: cfg.Value, CaseSensitive: cfg.CaseSensitive, Negate: cfg.Negate}, nil
	case "equals":
		return EqualsAssertion{Value: cfg.Value, Negate: cfg.Negate}, nil
	case "regex":
		if cfg.Value == "" {
			return nil, fmt.Errorf("regex.value is required")
		}
		compiled, err := regexp.Compile(cfg.Value)
		if err != nil {
			return nil, fmt.Errorf("compile regex: %w", err)
		}
		return RegexAssertion{Value: cfg.Value, Pattern: compiled, Negate: cfg.Negate}, nil
	case "is_json":
		return IsJSONAssertion{}, nil
	case "json_schema":
		return compileJSONSchema(cfg)
	case "one_of":
		if len(cfg.Values) == 0 {
			return nil, fmt.Errorf("one_of.values must not be empty")
		}
		seen := map[string]bool{}
		for _, value := range cfg.Values {
			if seen[value] {
				return nil, fmt.Errorf("one_of.values must be distinct")
			}
			seen[value] = true
		}
		return OneOfAssertion{Values: append([]string(nil), cfg.Values...)}, nil
	default:
		return nil, fmt.Errorf("unknown assertion type %q", cfg.Type)
	}
}

func CompileAll(configs []Config) ([]Assertion, error) {
	assertions := make([]Assertion, 0, len(configs))
	for i, cfg := range configs {
		a, err := Compile(cfg)
		if err != nil {
			return nil, fmt.Errorf("assertions[%d]: %w", i, err)
		}
		assertions = append(assertions, a)
	}
	return assertions, nil
}

type EqualsAssertion struct {
	Value  string
	Negate bool
}

func (a EqualsAssertion) Assert(actual string) AssertionResult {
	passed := (actual == a.Value) != a.Negate
	if passed {
		return AssertionResult{Passed: true, Message: "equals assertion passed", Code: "assertion_passed"}
	}
	return AssertionResult{Passed: false, Message: "equals assertion failed", Code: "assertion_failed"}
}

func (a EqualsAssertion) Name() string { return "equals" }

func (a EqualsAssertion) Describe() string { return "output should equal expected text" }

type RegexAssertion struct {
	Value   string
	Pattern *regexp.Regexp
	Negate  bool
}

func (a RegexAssertion) Assert(actual string) AssertionResult {
	passed := a.Pattern.MatchString(actual) != a.Negate
	if passed {
		return AssertionResult{Passed: true, Message: "regex assertion passed", Code: "assertion_passed"}
	}
	return AssertionResult{Passed: false, Message: "regex assertion failed", Code: "assertion_failed"}
}

func (a RegexAssertion) Name() string { return "regex" }

func (a RegexAssertion) Describe() string { return "output should match regex" }

type OneOfAssertion struct {
	Values []string
}

func (a OneOfAssertion) Assert(actual string) AssertionResult {
	for _, value := range a.Values {
		if actual == value {
			return AssertionResult{Passed: true, Message: "one_of assertion passed", Code: "assertion_passed"}
		}
	}
	return AssertionResult{Passed: false, Message: "one_of assertion failed", Code: "assertion_failed"}
}

func (a OneOfAssertion) Name() string { return "one_of" }

func (a OneOfAssertion) Describe() string { return "output should equal one allowed value" }

type IsJSONAssertion struct{}

func (a IsJSONAssertion) Assert(actual string) AssertionResult {
	if _, err := parseStrictJSON(actual); err != nil {
		return AssertionResult{Passed: false, Message: "is_json assertion failed", Code: "assertion_failed"}
	}
	return AssertionResult{Passed: true, Message: "is_json assertion passed", Code: "assertion_passed"}
}

func (a IsJSONAssertion) Name() string { return "is_json" }

func (a IsJSONAssertion) Describe() string { return "output should be exactly one JSON value" }

type JSONSchemaAssertion struct {
	Schema *jsonschema.Schema
}

func (a JSONSchemaAssertion) Assert(actual string) AssertionResult {
	value, err := parseStrictJSON(actual)
	if err != nil {
		return AssertionResult{Passed: false, Message: "json_schema assertion failed: invalid JSON", Code: "assertion_failed"}
	}
	if err := a.Schema.Validate(value); err != nil {
		return AssertionResult{Passed: false, Message: "json_schema assertion failed", Code: "assertion_failed"}
	}
	return AssertionResult{Passed: true, Message: "json_schema assertion passed", Code: "assertion_passed"}
}

func (a JSONSchemaAssertion) Name() string { return "json_schema" }

func (a JSONSchemaAssertion) Describe() string { return "output should satisfy JSON Schema" }

func compileJSONSchema(cfg Config) (Assertion, error) {
	if cfg.Schema == nil && cfg.SchemaFile == "" {
		return nil, fmt.Errorf("json_schema requires schema or schema_file")
	}
	if cfg.Schema != nil && cfg.SchemaFile != "" {
		return nil, fmt.Errorf("json_schema accepts only one of schema or schema_file")
	}

	var data []byte
	var err error
	if cfg.SchemaFile != "" {
		path := cfg.SchemaFile
		if !filepath.IsAbs(path) {
			path = filepath.Join(cfg.BaseDir, path)
		}
		data, err = os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read schema_file: %w", err)
		}
	} else {
		data, err = json.Marshal(cfg.Schema)
		if err != nil {
			return nil, fmt.Errorf("marshal schema: %w", err)
		}
	}

	if containsExternalRef(data) {
		return nil, fmt.Errorf("json_schema supports only local refs")
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse schema JSON: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	if err := compiler.AddResource("schema.json", doc); err != nil {
		return nil, fmt.Errorf("add schema resource: %w", err)
	}
	schema, err := compiler.Compile("schema.json")
	if err != nil {
		return nil, fmt.Errorf("compile schema: %w", err)
	}
	return JSONSchemaAssertion{Schema: schema}, nil
}

func containsExternalRef(data []byte) bool {
	var walk func(any) bool
	walk = func(value any) bool {
		switch typed := value.(type) {
		case map[string]any:
			for key, value := range typed {
				if key == "$ref" {
					ref, ok := value.(string)
					if ok && ref != "" && !strings.HasPrefix(ref, "#") {
						return true
					}
				}
				if walk(value) {
					return true
				}
			}
		case []any:
			for _, value := range typed {
				if walk(value) {
					return true
				}
			}
		}
		return false
	}
	var parsed any
	if err := json.Unmarshal(data, &parsed); err != nil {
		return false
	}
	return walk(parsed)
}

func parseStrictJSON(actual string) (any, error) {
	if err := jsonutil.Validate([]byte(actual)); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(actual)
	if strings.HasPrefix(trimmed, "```") {
		return nil, fmt.Errorf("code fences are not JSON")
	}
	dec := json.NewDecoder(strings.NewReader(actual))
	dec.UseNumber()
	value, err := decodeNoDuplicate(dec)
	if err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("trailing JSON data")
	}
	if token, err := dec.Token(); err == nil {
		return nil, fmt.Errorf("trailing JSON token %v", token)
	}
	return value, nil
}

func decodeNoDuplicate(dec *json.Decoder) (any, error) {
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := token.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := map[string]any{}
			seen := map[string]bool{}
			for dec.More() {
				keyToken, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyToken.(string)
				if !ok {
					return nil, fmt.Errorf("object key is not string")
				}
				if seen[key] {
					return nil, fmt.Errorf("duplicate object key %q", key)
				}
				seen[key] = true
				value, err := decodeNoDuplicate(dec)
				if err != nil {
					return nil, err
				}
				obj[key] = value
			}
			end, err := dec.Token()
			if err != nil {
				return nil, err
			}
			if end != json.Delim('}') {
				return nil, fmt.Errorf("expected object end")
			}
			return obj, nil
		case '[':
			var arr []any
			for dec.More() {
				value, err := decodeNoDuplicate(dec)
				if err != nil {
					return nil, err
				}
				arr = append(arr, value)
			}
			end, err := dec.Token()
			if err != nil {
				return nil, err
			}
			if end != json.Delim(']') {
				return nil, fmt.Errorf("expected array end")
			}
			return arr, nil
		}
	}
	return token, nil
}
