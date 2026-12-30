package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type ollamaProvider struct {
	model   string
	baseURL string
	client  *http.Client
	request RequestShape
}

// NewOllama creates an Ollama local inference provider
func NewOllama(cfg Config) (Provider, error) {
	if cfg.Model == "" {
		return nil, fmt.Errorf("ollama provider requires model")
	}
	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	if err := validateProviderBaseURL("ollama", baseURL, cfg.AllowCustomBaseURL); err != nil {
		return nil, err
	}
	return &ollamaProvider{
		model:   cfg.Model,
		baseURL: baseURL,
		client:  newHTTPClient(cfg.Timeout),
		request: cfg.Request,
	}, nil
}

func (o *ollamaProvider) Name() string { return "ollama" }

func (o *ollamaProvider) Generate(ctx context.Context, genReq Request) (Response, error) {
	start := time.Now()

	// Ollama's Generate endpoint
	payload := map[string]interface{}{
		"model":  o.model,
		"prompt": genReq.Prompt,
		"stream": false,
	}
	options := map[string]interface{}{}
	if o.request.Temperature != nil {
		options["temperature"] = *o.request.Temperature
	}
	if o.request.MaxTokens != nil {
		options["num_predict"] = *o.request.MaxTokens
	}
	if o.request.Seed != nil {
		options["seed"] = *o.request.Seed
	}
	if len(options) > 0 {
		payload["options"] = options
	}
	if o.request.JSONMode {
		payload["format"] = "json"
	}
	if len(o.request.ResponseSchema) > 0 {
		payload["format"] = o.request.ResponseSchema
	}
	if o.request.SystemPrompt != "" {
		// Ollama has a system field, so the system prompt is sent the way a
		// real application sends it rather than glued onto the user prompt.
		payload["system"] = o.request.SystemPrompt
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return Response{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", o.baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(httpReq)
	if err != nil {
		return Response{}, newNetworkError("ollama", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Response{}, statusError("ollama", resp)
	}
	var result struct {
		Model       string `json:"model"`
		DoneReason  string `json:"done_reason"`
		Response    string `json:"response"`
		Done        bool   `json:"done"`
		EvalCount   *int   `json:"eval_count"`        // Tokens generated
		PromptCount *int   `json:"prompt_eval_count"` // Tokens in prompt
	}

	respBody, err := readBody("ollama", resp.Body)
	if err != nil {
		return Response{}, err
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return Response{}, newDecodeError("ollama", err)
	}
	stopReason := ""
	if result.DoneReason == "length" {
		stopReason = StopCutOff
	}
	return Response{
		Text:       result.Response,
		TokensIn:   result.PromptCount,
		TokensOut:  result.EvalCount,
		Latency:    time.Since(start),
		Model:      servedModel(result.Model, o.model),
		StopReason: stopReason,
	}, nil
}

// ListModels returns available models from the local Ollama instance
func (o *ollamaProvider) ListModels(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", o.baseURL+"/api/tags", nil)
	if err != nil {
		return nil, err
	}

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	models := make([]string, len(result.Models))
	for i, m := range result.Models {
		models[i] = m.Name
	}
	return models, nil
}
