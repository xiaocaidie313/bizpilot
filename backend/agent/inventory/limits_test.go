package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
)

func TestExplicitOutputCapAndTruncatedCallsRemainSafe(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		requests, queries := 0, 0
		response := func(opts []model.Option) *schema.Message {
			requests++
			common := model.GetCommonOptions(nil, opts...)
			if common.MaxTokens == nil || *common.MaxTokens != 2048 {
				t.Error("explicit caller output cap changed")
			}
			m := calls(1, "incomplete")
			m.ResponseMeta = &schema.ResponseMeta{FinishReason: "length"}
			return m
		}
		chat := &recoveryModel{scriptedModel: &scriptedModel{generate: func(context.Context, []*schema.Message) (*schema.Message, error) { return nil, nil }}, stream: func(_ context.Context, _ []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
			return schema.StreamReaderFromArray([]*schema.Message{response(opts)}), nil
		}}
		// Generate's scripted helper does not retain options; use the streaming case
		// for the explicit cap and a separate native Generate model below.
		if !streaming {
			chat.scriptedModel.generate = func(context.Context, []*schema.Message) (*schema.Message, error) {
				requests++
				m := calls(1, "incomplete")
				m.ResponseMeta = &schema.ResponseMeta{FinishReason: "length"}
				return m, nil
			}
		}
		request := queryInput()
		request.Streaming = streaming
		request.MaxTokens = 2048
		err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
			queries++
			return json.RawMessage(`{}`), nil
		})}, func(Event) error { return nil })
		if !errors.Is(err, ErrOutputTruncated) || requests != 2 || queries != 0 {
			t.Fatal(streaming, requests, queries, err)
		}
	}
}

func TestExecutionLimitsConfiguration(t *testing.T) {
	for _, name := range []string{"BIZPILOT_AGENT_MODEL_REQUESTS", "BIZPILOT_AGENT_TOOL_CALLS", "BIZPILOT_AGENT_TIMEOUT", "BIZPILOT_AGENT_OUTPUT_TOKENS", "BIZPILOT_AGENT_RECOVERY_OUTPUT_TOKENS"} {
		t.Setenv(name, "")
	}
	l, err := LimitsFromEnv()
	if err != nil || l.ModelRequests != 8 || l.ToolCalls != 16 || l.Timeout != 3*time.Minute || l.OutputTokens != 8192 || l.RecoveryOutputTokens != 16384 {
		t.Fatal(l, err)
	}
	t.Setenv("BIZPILOT_AGENT_MODEL_REQUESTS", "6")
	t.Setenv("BIZPILOT_AGENT_TOOL_CALLS", "12")
	t.Setenv("BIZPILOT_AGENT_TIMEOUT", "2m")
	t.Setenv("BIZPILOT_AGENT_OUTPUT_TOKENS", "4096")
	l, err = LimitsFromEnv()
	if err != nil || l.ModelRequests != 6 || l.ToolCalls != 12 || l.Timeout != 2*time.Minute || l.OutputTokens != 4096 {
		t.Fatal(l, err)
	}
	t.Setenv("BIZPILOT_AGENT_MODEL_REQUESTS", "0")
	if _, err = LimitsFromEnv(); err == nil {
		t.Fatal("unbounded/invalid limit accepted")
	}
}

func TestDefaultAgentCanFinishAfterFiveEvidenceRounds(t *testing.T) {
	requests, queries := 0, 0
	chat := &recoveryModel{stream: func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
		requests++
		if requests <= 5 {
			return schema.StreamReaderFromArray([]*schema.Message{calls(1, fmt.Sprintf("evidence-%d", requests))}), nil
		}
		return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, Content: "已核对五步经营依据。"}}), nil
	}}
	request := queryInput()
	request.Trace = true
	request.Streaming = true
	err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
		queries++
		return json.RawMessage(`{"data":{"stock":3}}`), nil
	})}, func(Event) error { return nil })
	if err != nil || requests != 6 || queries != 5 {
		t.Fatal(requests, queries, err)
	}
}

func TestTruncatedNativeCallIsRegeneratedWithoutRepeatingEvidence(t *testing.T) {
	requests, queries := 0, 0
	budgets := []int{}
	chat := &recoveryModel{stream: func(_ context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
		requests++
		options := model.GetCommonOptions(nil, opts...)
		if options.MaxTokens != nil {
			budgets = append(budgets, *options.MaxTokens)
		}
		switch requests {
		case 1:
			return schema.StreamReaderFromArray([]*schema.Message{calls(1, "evidence")}), nil
		case 2:
			m := calls(1, "incomplete")
			m.ToolCalls[0].Function.Arguments = `{"unfinished":`
			m.ResponseMeta = &schema.ResponseMeta{FinishReason: "length"}
			return schema.StreamReaderFromArray([]*schema.Message{m}), nil
		case 3:
			results := 0
			for _, m := range input {
				if m.Role == schema.Tool {
					results++
				}
			}
			if results != 1 {
				t.Error("lost prior evidence", results)
			}
			return schema.StreamReaderFromArray([]*schema.Message{calls(1, "complete")}), nil
		default:
			return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, Content: "已有依据保持完整，查询已完成。"}}), nil
		}
	}}
	request := queryInput()
	request.Trace = true
	request.Streaming = true
	err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
		queries++
		return json.RawMessage(`{"data":{"stock":3}}`), nil
	})}, func(Event) error { return nil })
	if err != nil || requests != 4 || queries != 2 || len(budgets) != 4 || budgets[1] != 8192 || budgets[2] != 16384 {
		t.Fatal(requests, queries, budgets, err)
	}
}

func TestLastAllowedRequestCanSaveDraftAndShowVerifiedReceipt(t *testing.T) {
	requests, saves := 0, 0
	chat := &recoveryModel{stream: func(_ context.Context, _ []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
		requests++
		if requests < 3 {
			return schema.StreamReaderFromArray([]*schema.Message{calls(1, fmt.Sprintf("evidence-%d", requests))}), nil
		}
		common := model.GetCommonOptions(nil, opts...)
		if common.ToolChoice != nil && *common.ToolChoice == schema.ToolChoiceForbidden {
			t.Error("last request cannot save a draft")
		}
		return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "save", Type: "function", Function: schema.FunctionCall{Name: "create_decision_draft", Arguments: `{}`}}}}}), nil
	}}
	request := queryInput()
	request.Trace = true
	request.Streaming = true
	request.Limits = Limits{ModelRequests: 3}
	tools := []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) { return json.RawMessage(`{}`), nil }), {Name: "create_decision_draft", Parameters: &jsonschema.Schema{Type: "object"}, Query: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		saves++
		return json.RawMessage(`{"data":{"id":17,"status":"pending"}}`), nil
	}}}
	final := ""
	err := Run(context.Background(), chat, request, tools, func(e Event) error {
		if e.Type == "replace" {
			final = e.Text
		}
		return nil
	})
	if err != nil || requests != 3 || saves != 1 || !strings.Contains(final, "decision_id=17") {
		t.Fatal(requests, saves, final, err)
	}
}

func TestSavedDraftDoesNotGetSavedAgainWhenFinalAnswerIsTruncated(t *testing.T) {
	requests, saves := 0, 0
	chat := &recoveryModel{stream: func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
		requests++
		if requests == 1 {
			return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "save", Type: "function", Function: schema.FunctionCall{Name: "create_decision_draft", Arguments: `{}`}}}}}), nil
		}
		return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, Content: "正在解释", ResponseMeta: &schema.ResponseMeta{FinishReason: "length"}}}), nil
	}}
	request := queryInput()
	request.Trace = true
	request.Streaming = true
	tools := []Tool{{Name: "create_decision_draft", Parameters: &jsonschema.Schema{Type: "object"}, Query: func(context.Context, json.RawMessage) (json.RawMessage, error) {
		saves++
		return json.RawMessage(`{"data":{"id":18,"status":"pending"}}`), nil
	}}}
	final := ""
	err := Run(context.Background(), chat, request, tools, func(e Event) error {
		if e.Type == "replace" {
			final = e.Text
		}
		return nil
	})
	if err != nil || requests != 2 || saves != 1 || !strings.Contains(final, "decision_id=18") {
		t.Fatal(requests, saves, final, err)
	}
}
