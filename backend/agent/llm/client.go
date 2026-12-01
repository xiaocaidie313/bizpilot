package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxResponseBytes = 4 << 20

// Client is safe for concurrent use. It does not retain conversation history.
type Client struct {
	endpoint   string
	apiKey     string
	model      string
	timeout    time.Duration
	httpClient *http.Client
}

// APIError describes a provider's non-2xx response. Message is intended for
// diagnostics; avoid displaying upstream error details directly to end users.
type APIError struct {
	StatusCode int
	RequestID  string
	Message    string
	Type       string
	Code       json.RawMessage
}

func (e *APIError) Error() string {
	return fmt.Sprintf("llm: API returned HTTP %d: %s", e.StatusCode, e.Message)
}

func NewClient(cfg Config) (*Client, error) {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	cfg.Model = strings.TrimSpace(cfg.Model)
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("llm: BaseURL must be an absolute HTTP(S) API base URL without credentials, query or fragment")
	}
	if cfg.APIKey == "" || strings.ContainsAny(cfg.APIKey, "\r\n") {
		return nil, fmt.Errorf("llm: APIKey is required and must not contain newlines")
	}
	if cfg.Model == "" {
		return nil, fmt.Errorf("llm: Model is required")
	}
	if cfg.Timeout < 0 {
		return nil, fmt.Errorf("llm: Timeout must not be negative")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = defaultTimeout
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{}
	}
	return &Client{
		endpoint: cfg.BaseURL + "/chat/completions",
		apiKey:   cfg.APIKey, model: cfg.Model,
		timeout: cfg.Timeout, httpClient: cfg.HTTPClient,
	}, nil
}

// Chat performs one non-streaming request without automatic retries. Supply the
// full message history for multi-turn conversations. Transport errors preserve
// their cause, so callers can use errors.Is for cancellation and deadlines.
func (c *Client) Chat(ctx context.Context, input ChatRequest) (*ChatResponse, error) {
	if len(input.Messages) == 0 {
		return nil, fmt.Errorf("llm: at least one message is required")
	}
	for i, message := range input.Messages {
		switch message.Role {
		case RoleSystem, RoleUser, RoleAssistant:
		default:
			return nil, fmt.Errorf("llm: message %d has an unsupported role", i)
		}
		if strings.TrimSpace(message.Content) == "" {
			return nil, fmt.Errorf("llm: message %d content is required", i)
		}
	}
	if input.MaxTokens < 0 {
		return nil, fmt.Errorf("llm: MaxTokens must not be negative")
	}
	if t := input.Temperature; t != nil && (math.IsNaN(*t) || math.IsInf(*t, 0) || *t < 0 || *t > 2) {
		return nil, fmt.Errorf("llm: Temperature must be between 0 and 2")
	}
	payload := struct {
		Model string `json:"model"`
		ChatRequest
		Stream bool `json:"stream"`
	}{Model: c.model, ChatRequest: input}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("llm: encode request: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("llm: create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("llm: send request: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("llm: read response: %w", err)
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf("llm: response exceeds %d bytes", maxResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{StatusCode: resp.StatusCode, RequestID: resp.Header.Get("X-Request-ID"), Message: http.StatusText(resp.StatusCode)}
		var envelope struct {
			Error struct {
				Message string          `json:"message"`
				Type    string          `json:"type"`
				Code    json.RawMessage `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal(data, &envelope) == nil {
			if envelope.Error.Message != "" {
				apiErr.Message = envelope.Error.Message
			}
			apiErr.Type, apiErr.Code = envelope.Error.Type, envelope.Error.Code
		}
		return nil, apiErr
	}
	var output ChatResponse
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, fmt.Errorf("llm: decode response: %w", err)
	}
	if len(output.Choices) == 0 {
		return nil, fmt.Errorf("llm: response contains no choices")
	}
	return &output, nil
}
