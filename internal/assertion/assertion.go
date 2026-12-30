package assertion

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/nobi004/driftgate/internal/jsonutil"
	"github.com/nobi004/driftgate/internal/safefile"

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
	Type  string
	Value string
	// CaseSensitive is a pointer so that an unset value can be told apart from
	// an explicit false. The default is case sensitive, which is what the
	// equals, regex and one_of assertions have always done.
	CaseSensitive *bool
	Negate        bool
	Schema        any
	SchemaFile    string
	Values        []string
	BaseDir       string
	// Max caps the length of the output for the assertion types that support
	// it. A value of zero means the cap was not set.
	Max int
}

// supportedFields lists, per assertion type, the optional fields the type
// understands.
//
// An assertion that does not understand a field must reject it. Accepting a
// field and then ignoring it lets a suite say something it does not do, which
// is how a gate ends up passing when the author expected it to fail.
var supportedFields = map[string]map[string]bool{
	"contains":    {"case_sensitive": true, "negate": true},
	"equals":      {"case_sensitive": true, "negate": true},
	"regex":       {"case_sensitive": true, "negate": true},
	"one_of":      {"case_sensitive": true, "negate": true},
	"is_json":     {"negate": true},
	"json_schema": {"negate": true},
}

func Compile(cfg Config) (Assertion, error) {
	if err := validateAssertionFields(cfg); err != nil {
		return nil, err
	}
	caseSensitive := true
	if cfg.CaseSensitive != nil {
		caseSensitive = *cfg.CaseSensitive
	}
	switch cfg.Type {
	case "contains":
		if cfg.Value == "" {
			return nil, fmt.Errorf("contains.value is required")
		}
		return ContainsAssertion{Value: cfg.Value, CaseSensitive: caseSensitive, Negate: cfg.Negate}, nil
	case "equals":
		return EqualsAssertion{Value: cfg.Value, CaseSensitive: caseSensitive, Negate: cfg.Negate}, nil
	case "regex":
		if cfg.Value == "" {
			return nil, fmt.Errorf("regex.value is required")
		}
		compiled, err := regexp.Compile(cfg.Value)
		if err != nil {
			return nil, fmt.Errorf("compile regex: %w", err)
		}
		if !caseSensitive {
			// The regex engine applies the mode. Changing the case of the
			// pattern would alter classes such as \S.
			compiled, err = regexp.Compile("(?i)" + cfg.Value)
			if err != nil {
				return nil, fmt.Errorf("compile regex: %w", err)
			}
		}
		return RegexAssertion{Value: cfg.Value, Pattern: compiled, CaseSensitive: caseSensitive, Negate: cfg.Negate}, nil
	case "is_json":
		return IsJSONAssertion{Negate: cfg.Negate}, nil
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
		return OneOfAssertion{
			Values:        append([]string(nil), cfg.Values...),
			CaseSensitive: caseSensitive,
			Negate:        cfg.Negate,
		}, nil
	default:
		return nil, fmt.Errorf("unknown assertion type %q", cfg.Type)
	}
}

// validateAssertionFields rejects an optional field an assertion type does
// not support.
//
// The rule exists because a silently ignored field is worse than a rejected
// one: a suite that sets negate on a one_of assertion and passes when the
// output was wrong is a gate that lies.
func validateAssertionFields(cfg Config) error {
	supported, ok := supportedFields[cfg.Type]
	if !ok {
		// An unknown type is reported by Compile with a clearer message.
		return nil
	}
	if cfg.CaseSensitive != nil && !supported["case_sensitive"] {
		return fmt.Errorf("%s does not support case_sensitive", cfg.Type)
	}
	if cfg.Negate && !supported["negate"] {
		return fmt.Errorf("%s does not support negate", cfg.Type)
	}
	if cfg.Max != 0 {
		return fmt.Errorf("%s does not support max", cfg.Type)
	}
	return nil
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
	Value         string
	CaseSensitive bool
	Negate        bool
}

func (a EqualsAssertion) Assert(actual string) AssertionResult {
	equal := actual == a.Value
	if !a.CaseSensitive {
		equal = strings.EqualFold(actual, a.Value)
	}
	passed := equal != a.Negate
	if passed {
		return AssertionResult{Passed: true, Message: "equals assertion passed", Code: "assertion_passed"}
	}
	return failed(a.Name(), expectation(a.Negate, "equal", quoted(a.Value)), actual)
}

func (a EqualsAssertion) Name() string {
	if a.Negate {
		return "not_equals"
	}
	return "equals"
}

func (a EqualsAssertion) Describe() string {
	if a.Negate {
		return "output should not equal expected text"
	}
	return "output should equal expected text"
}

type RegexAssertion struct {
	Value         string
	Pattern       *regexp.Regexp
	CaseSensitive bool
	Negate        bool
}

func (a RegexAssertion) Assert(actual string) AssertionResult {
	passed := a.Pattern.MatchString(actual) != a.Negate
	if passed {
		return AssertionResult{Passed: true, Message: "regex assertion passed", Code: "assertion_passed"}
	}
	return failed(a.Name(), expectation(a.Negate, "match", "/"+shorten(a.Value)+"/"), actual)
}

func (a RegexAssertion) Name() string {
	if a.Negate {
		return "not_regex"
	}
	return "regex"
}

func (a RegexAssertion) Describe() string {
	if a.Negate {
		return "output should not match regex"
	}
	return "output should match regex"
}

type OneOfAssertion struct {
	Values        []string
	CaseSensitive bool
	Negate        bool
}

func (a OneOfAssertion) Assert(actual string) AssertionResult {
	found := false
	for _, value := range a.Values {
		if actual == value || (!a.CaseSensitive && strings.EqualFold(actual, value)) {
			found = true
			break
		}
	}
	passed := found != a.Negate
	if passed {
		return AssertionResult{Passed: true, Message: "one_of assertion passed", Code: "assertion_passed"}
	}
	return failed(a.Name(), expectation(a.Negate, "be", "one of "+quoted(a.Values...)), actual)
}

func (a OneOfAssertion) Name() string {
	if a.Negate {
		return "not_one_of"
	}
	return "one_of"
}

func (a OneOfAssertion) Describe() string {
	if a.Negate {
		return "output should not equal one allowed value"
	}
	return "output should equal one allowed value"
}

type IsJSONAssertion struct {
	Negate bool
}

func (a IsJSONAssertion) Assert(actual string) AssertionResult {
	if _, err := parseStrictJSON(actual); err != nil {
		if a.Negate {
			return AssertionResult{Passed: true, Message: "is_json assertion passed", Code: "assertion_passed"}
		}
		return failed(a.Name(), whyNotJSON(actual), actual)
	}
	if a.Negate {
		return failed(a.Name(), "expected the answer not to be JSON", actual)
	}
	return AssertionResult{Passed: true, Message: "is_json assertion passed", Code: "assertion_passed"}
}

func (a IsJSONAssertion) Name() string {
	if a.Negate {
		return "not_is_json"
	}
	return "is_json"
}

func (a IsJSONAssertion) Describe() string {
	if a.Negate {
		return "output should not be exactly one JSON value"
	}
	return "output should be exactly one JSON value"
}

type JSONSchemaAssertion struct {
	Schema *jsonschema.Schema
	Negate bool
	// names are the property names the schema declares.
	names map[string]bool
}

func (a JSONSchemaAssertion) Assert(actual string) AssertionResult {
	problem := a.check(actual)
	if (problem == "") != a.Negate {
		return AssertionResult{Passed: true, Message: "json_schema assertion passed", Code: "assertion_passed"}
	}
	if a.Negate {
		problem = "expected the answer not to satisfy the schema"
	}
	return failed(a.Name(), problem, actual)
}

// check returns why the answer does not satisfy the schema, or nothing when it
// does.
func (a JSONSchemaAssertion) check(actual string) string {
	value, err := parseStrictJSON(actual)
	if err != nil {
		return whyNotJSON(actual)
	}
	if err := a.Schema.Validate(value); err != nil {
		return schemaProblems(err, a.names)
	}
	return ""
}

func (a JSONSchemaAssertion) Name() string {
	if a.Negate {
		return "not_json_schema"
	}
	return "json_schema"
}

func (a JSONSchemaAssertion) Describe() string {
	if a.Negate {
		return "output should not satisfy JSON Schema"
	}
	return "output should satisfy JSON Schema"
}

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
		data, err = safefile.ReadInRoot(cfg.BaseDir, cfg.SchemaFile)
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
	names := map[string]bool{}
	schemaNames(doc, names)
	return JSONSchemaAssertion{Schema: schema, Negate: cfg.Negate, names: names}, nil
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
