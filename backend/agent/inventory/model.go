package inventory

import (
	"bizpilot/agent/llm"
	"context"
	"errors"
	"fmt"

	openai "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	provider "github.com/meguminnnnnnnnn/go-openai"
)

// ProviderError carries only status, never a provider body or credential.
type ProviderError struct{ Status int }

func (e *ProviderError) Error() string { return fmt.Sprintf("model provider HTTP %d", e.Status) }

func NewModel(ctx context.Context, cfg llm.Config) (model.BaseChatModel, error) {
	client, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		BaseURL: cfg.BaseURL, APIKey: cfg.APIKey, Model: cfg.Model,
		Timeout: cfg.Timeout, HTTPClient: cfg.HTTPClient,
	})
	if err != nil {
		return nil, err
	}
	return &providerModel{BaseChatModel: client}, nil
}

type providerModel struct{ model.BaseChatModel }

func (m *providerModel) Generate(ctx context.Context, messages []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	message, err := m.BaseChatModel.Generate(ctx, messages, opts...)
	var api *provider.APIError
	var request *provider.RequestError
	if errors.As(err, &api) {
		return nil, &ProviderError{Status: api.HTTPStatusCode}
	}
	if errors.As(err, &request) {
		return nil, &ProviderError{Status: request.HTTPStatusCode}
	}
	return message, err
}
