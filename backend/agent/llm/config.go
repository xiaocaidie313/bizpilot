package llm

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const defaultTimeout = 60 * time.Second

// Config configures a Chat Completions compatible endpoint.
type Config struct {
	BaseURL    string
	APIKey     string
	Model      string
	Timeout    time.Duration
	HTTPClient *http.Client
}

// ConfigFromEnv reads process environment variables; it does not load .env files.
// NewClient validates the required fields.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		BaseURL: strings.TrimSpace(os.Getenv("LLM_BASE_URL")),
		APIKey:  strings.TrimSpace(os.Getenv("LLM_API_KEY")),
		Model:   strings.TrimSpace(os.Getenv("LLM_MODEL")),
		Timeout: defaultTimeout,
	}
	if value := strings.TrimSpace(os.Getenv("LLM_TIMEOUT")); value != "" {
		timeout, err := time.ParseDuration(value)
		if err != nil || timeout <= 0 {
			return Config{}, fmt.Errorf("llm: LLM_TIMEOUT must be a positive duration, for example 60s")
		}
		cfg.Timeout = timeout
	}
	return cfg, nil
}
