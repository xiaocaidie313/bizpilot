package inventory

import (
	"bizpilot/agent/llm"
	"context"
	"errors"
	"fmt"
	"io"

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
	return message, safeProviderError(err)
}

// Normalize stream-opening and receive-time HTTP errors just like Generate. Never
// send provider diagnostic bodies or credentials to the conversation audit.
func safeProviderError(err error) error {
	var component *openai.APIError
	if errors.As(err, &component) {
		return &ProviderError{Status: component.HTTPStatusCode}
	}
	var api *provider.APIError
	var request *provider.RequestError
	if errors.As(err, &api) {
		return &ProviderError{Status: api.HTTPStatusCode}
	}
	if errors.As(err, &request) {
		return &ProviderError{Status: request.HTTPStatusCode}
	}
	return err
}
func (m *providerModel) Stream(ctx context.Context, messages []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	stream, err := m.BaseChatModel.Stream(ctx, messages, opts...)
	if err != nil {
		return nil, safeProviderError(err)
	}
	reader, writer := schema.Pipe[*schema.Message](1)
	go func() {
		defer writer.Close()
		defer stream.Close()
		for {
			message, err := stream.Recv()
			if err == io.EOF {
				return
			}
			if err != nil {
				writer.Send(nil, safeProviderError(err))
				return
			}
			if writer.Send(message, nil) {
				return
			}
		}
	}()
	return reader, nil
}
