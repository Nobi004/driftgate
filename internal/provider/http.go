package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/nobi004/driftgate/internal/jsonutil"
)

type httpProvider struct {
	cfg    HTTPConfig
	client *http.Client
}

func NewHTTP(cfg Config) (Provider, error) {
	if cfg.HTTP.URL == "" {
		return nil, fmt.Errorf("http provider requires http.url")
	}
	parsed, err := url.Parse(cfg.HTTP.URL)
	if err != nil {
		return nil, fmt.Errorf("parse http.url: %w", err)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("http.url must not contain credentials")
	}
	if parsed.Scheme != "https" && !isLoopbackHost(parsed.Hostname()) {
		return nil, fmt.Errorf("http provider requires https except loopback")
	}
	if cfg.HTTP.Body == nil {
		return nil, fmt.Errorf("http.body is required")
	}
	return &httpProvider{cfg: cfg.HTTP, client: newHTTPClient(cfg.Timeout)}, nil
}

func (p *httpProvider) Name() string { return "http" }

func (p *httpProvider) Generate(ctx context.Context, req Request) (Response, error) {
	start := time.Now()
	bodyValue, err := renderBody(p.cfg.Body, req.Prompt)
	if err != nil {
		return Response{}, err
	}
	body, err := json.Marshal(bodyValue)
	if err != nil {
		return Response{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	for name, header := range p.cfg.Headers {
		if strings.EqualFold(name, "Host") || strings.EqualFold(name, "Content-Length") {
			return Response{}, newConfigError("http", fmt.Errorf("http header %q is not allowed", name))
		}
		if err := validateHeaderEnv(name, header.Env, p.cfg.AllowedHeaderEnvs); err != nil {
			return Response{}, newConfigError("http", err)
		}
		value := os.Getenv(header.Env)
		if value == "" {
			return Response{}, newConfigError("http", fmt.Errorf("environment variable %s is not set (http header %s)", header.Env, name))
		}
		httpReq.Header.Set(name, header.Prefix+value)
	}

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return Response{}, newNetworkError("http", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Response{}, statusError("http", resp)
	}
	respBody, err := readBody("http", resp.Body)
	if err != nil {
		return Response{}, err
	}
	var decoded any
	if err := jsonutil.Validate(respBody); err != nil {
		return Response{}, newDecodeError("http", err)
	}
	dec := json.NewDecoder(bytes.NewReader(respBody))
	dec.UseNumber()
	if err := dec.Decode(&decoded); err != nil {
		return Response{}, newDecodeError("http", err)
	}
	selected, err := resolvePointer(decoded, p.cfg.ResponsePointer)
	if err != nil {
		return Response{}, newDecodeError("http", err)
	}
	text, err := renderSelectedValue(selected)
	if err != nil {
		return Response{}, newDecodeError("http", err)
	}
	return Response{Text: text, Latency: time.Since(start)}, nil
}

// renderSelectedValue converts the value a response pointer selected into the
// text that assertions evaluate.
//
// A string is returned unchanged, which preserves the existing behaviour for
// endpoints that return a bare string. Any other JSON value is serialised as
// canonical JSON: object keys are sorted and numbers keep their original
// literal form, so the same response always produces the same text.
func renderSelectedValue(selected any) (string, error) {
	if text, ok := selected.(string); ok {
		return text, nil
	}
	encoded, err := canonicalJSON(selected)
	if err != nil {
		return "", err
	}
	return encoded, nil
}

// canonicalJSON serialises a decoded JSON value deterministically.
// encoding/json emits object keys in sorted order, so the same response
// always produces the same text.
func canonicalJSON(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode selected response value: %w", err)
	}
	return string(encoded), nil
}

func newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func isLoopbackURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return isLoopbackHost(parsed.Hostname())
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func renderBody(value any, prompt string) (any, error) {
	switch typed := value.(type) {
	case string:
		tmpl, err := template.New("body").Option("missingkey=error").Parse(typed)
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		if err := tmpl.Execute(&b, map[string]string{"Prompt": prompt}); err != nil {
			return nil, err
		}
		return b.String(), nil
	case map[string]any:
		out := map[string]any{}
		for key, child := range typed {
			rendered, err := renderBody(child, prompt)
			if err != nil {
				return nil, err
			}
			out[key] = rendered
		}
		return out, nil
	case []any:
		out := make([]any, 0, len(typed))
		for _, child := range typed {
			rendered, err := renderBody(child, prompt)
			if err != nil {
				return nil, err
			}
			out = append(out, rendered)
		}
		return out, nil
	default:
		return value, nil
	}
}

func resolvePointer(value any, pointer string) (any, error) {
	if pointer == "" {
		return value, nil
	}
	if !strings.HasPrefix(pointer, "/") {
		return nil, fmt.Errorf("response pointer must be empty or start with /")
	}
	current := value
	for _, rawPart := range strings.Split(pointer[1:], "/") {
		part := strings.ReplaceAll(strings.ReplaceAll(rawPart, "~1", "/"), "~0", "~")
		switch typed := current.(type) {
		case map[string]any:
			next, ok := typed[part]
			if !ok {
				return nil, fmt.Errorf("response pointer path not found")
			}
			current = next
		case []any:
			index, err := parsePointerIndex(part)
			if err != nil {
				return nil, err
			}
			if index < 0 || index >= len(typed) {
				return nil, fmt.Errorf("response pointer path not found")
			}
			current = typed[index]
		default:
			return nil, fmt.Errorf("response pointer cannot descend into non-container")
		}
	}
	return current, nil
}

func parsePointerIndex(part string) (int, error) {
	if part == "" {
		return 0, fmt.Errorf("response pointer array index is empty")
	}
	if len(part) > 1 && part[0] == '0' {
		return 0, fmt.Errorf("response pointer array index must not contain leading zeroes")
	}
	for _, r := range part {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("response pointer array index must be numeric")
		}
	}
	index, err := strconv.Atoi(part)
	if err != nil {
		return 0, fmt.Errorf("response pointer array index out of range")
	}
	return index, nil
}
