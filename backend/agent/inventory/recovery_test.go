package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

type recoveryModel struct {
	*scriptedModel
	stream func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error)
}

func (m *recoveryModel) Stream(ctx context.Context, messages []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return m.stream(ctx, messages, opts...)
}

func TestStreamingRecoveryReusesEvidenceAndKeepsToolsAvailable(t *testing.T) {
	requests, queries, audited, replacements := 0, 0, 0, 0
	chat := &recoveryModel{stream: func(_ context.Context, messages []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
		requests++
		if requests < 3 {
			return schema.StreamReaderFromArray([]*schema.Message{calls(1, fmt.Sprintf("stock-%d", requests))}), nil
		}
		if requests == 3 {
			return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, ReasoningContent: "private reasoning", ResponseMeta: &schema.ResponseMeta{FinishReason: "length", Usage: &schema.TokenUsage{CompletionTokens: 2048}}}}), nil
		}
		options := model.GetCommonOptions(nil, opts...)
		if options.ToolChoice != nil && *options.ToolChoice == schema.ToolChoiceForbidden {
			t.Error("recovery unnecessarily disabled tools")
		}
		if options.MaxTokens == nil || *options.MaxTokens != MaximumOutputTokens {
			t.Error("truncated output did not increase its budget")
		}
		results := 0
		for _, message := range messages {
			if message.Role == schema.Tool && strings.Contains(message.Content, `"stock":3`) {
				results++
			}
		}
		if results != 2 {
			t.Errorf("recovery lost original tool results: %d", results)
		}
		return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, Content: "库存3件，预算未知；本次尚未保存方案。", ResponseMeta: &schema.ResponseMeta{FinishReason: "stop"}}}), nil
	}}
	request := queryInput()
	request.Streaming, request.Trace = true, true
	err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
		queries++
		return json.RawMessage(`{"data":{"stock":3}}`), nil
	})}, func(event Event) error {
		if event.Type == "model_message" {
			audited++
		}
		if event.Type == "replace" && event.Text != "" {
			replacements++
		}
		if strings.Contains(event.Text, "private reasoning") {
			t.Error("reasoning was exposed")
		}
		return nil
	})
	if err != nil || requests != 4 || queries != 2 || audited != 4 || replacements != 1 {
		t.Fatalf("recovery failed: requests=%d tools=%d audit=%d final=%d error=%v", requests, queries, audited, replacements, err)
	}
}

func TestStreamingEmptyRecoveryStopsAfterOneAttempt(t *testing.T) {
	for _, finish := range []string{"stop", "length"} {
		t.Run(finish, func(t *testing.T) {
			requests := 0
			chat := &recoveryModel{stream: func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
				requests++
				return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, ReasoningContent: "private", ResponseMeta: &schema.ResponseMeta{FinishReason: finish}}}), nil
			}}
			request := queryInput()
			request.Streaming, request.Trace = true, true
			err := Run(context.Background(), chat, request, nil, func(Event) error { return nil })
			want := ErrEmptyResponse
			if finish == "length" {
				want = ErrOutputTruncated
			}
			if !errors.Is(err, want) || requests != 2 {
				t.Fatalf("requests=%d error=%v", requests, err)
			}
		})
	}
}

func TestStreamingTruncatedToolCallCannotExecute(t *testing.T) {
	queries := 0
	chat := &recoveryModel{stream: func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
		message := calls(1, "truncated")
		message.ResponseMeta = &schema.ResponseMeta{FinishReason: "length"}
		return schema.StreamReaderFromArray([]*schema.Message{message}), nil
	}}
	request := queryInput()
	request.Streaming, request.Trace = true, true
	err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
		queries++
		return json.RawMessage(`{}`), nil
	})}, func(Event) error { return nil })
	if !errors.Is(err, ErrOutputTruncated) || queries != 0 {
		t.Fatalf("truncated call ran: tools=%d error=%v", queries, err)
	}
}
