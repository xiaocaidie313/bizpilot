package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
)

type scriptedModel struct {
	generate func(context.Context, []*schema.Message) (*schema.Message, error)
}

func (m *scriptedModel) Generate(ctx context.Context, messages []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return m.generate(ctx, messages)
}
func (*scriptedModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, errors.New("unexpected streaming model call")
}
func calls(count int, prefix string) *schema.Message {
	message := &schema.Message{Role: schema.Assistant}
	for i := 0; i < count; i++ {
		message.ToolCalls = append(message.ToolCalls, schema.ToolCall{ID: fmt.Sprintf("%s-%d", prefix, i), Type: "function", Function: schema.FunctionCall{Name: "get_inventory_summary", Arguments: `{}`}})
	}
	return message
}
func stockTool(query func(context.Context, json.RawMessage) (json.RawMessage, error)) Tool {
	return Tool{Name: "get_inventory_summary", Label: "库存概况", Description: "测试库存查询", Parameters: &jsonschema.Schema{Type: "object"}, Query: query}
}
func queryInput() Request {
	return Request{Messages: []*schema.Message{schema.UserMessage("哪些商品库存不足？")}, Page: "products", Path: "/products"}
}

func TestEinoToolLoopAndEvidence(t *testing.T) {
	var requests, queries int
	chat := &scriptedModel{generate: func(_ context.Context, messages []*schema.Message) (*schema.Message, error) {
		requests++
		if requests == 1 {
			return calls(1, "stock"), nil
		}
		last := messages[len(messages)-1]
		if last.Role != schema.Tool || last.ToolCallID != "stock-0" || last.Content != `{"data":{"stock":3}}` {
			t.Errorf("tool result not fed back: %+v", last)
		}
		return &schema.Message{Role: schema.Assistant, Content: "当前库存3件；没有采购周期，不能预测断货日期。"}, nil
	}}
	var events []Event
	err := Run(context.Background(), chat, queryInput(), []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
		queries++
		return json.RawMessage(`{"data":{"stock":3}}`), nil
	})}, func(e Event) error { events = append(events, e); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 || queries != 1 || len(events) != 5 || events[1].Type != "tool_start" || events[2].Type != "tool_result" || events[4].Type != "replace" || events[4].ModelRequests != 2 {
		t.Fatalf("wrong Eino lifecycle: requests=%d queries=%d events=%+v", requests, queries, events)
	}
}

func TestEinoExecutionLimits(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		callsPerRound         int
		wantModels, wantTools int
		resource              string
	}{{"model requests", 1, 4, 4, "model_requests"}, {"tool calls", 9, 1, 8, "tool_calls"}} {
		t.Run(tc.name, func(t *testing.T) {
			var models, queries atomic.Int32
			chat := &scriptedModel{generate: func(context.Context, []*schema.Message) (*schema.Message, error) {
				n := models.Add(1)
				return calls(tc.callsPerRound, fmt.Sprint(n)), nil
			}}
			request := queryInput()
			request.Limits = Limits{ModelRequests: 4, ToolCalls: 8}
			err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
				queries.Add(1)
				return json.RawMessage(`{}`), nil
			})}, func(Event) error { return nil })
			var limit *LimitError
			if !errors.As(err, &limit) || limit.Resource != tc.resource || int(models.Load()) != tc.wantModels || int(queries.Load()) != tc.wantTools {
				t.Fatalf("limit escaped: models=%d tools=%d err=%v", models.Load(), queries.Load(), err)
			}
		})
	}
}

func TestEinoCancellationAndUnknownTool(t *testing.T) {
	t.Run("cancel provider", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		var observed atomic.Bool
		chat := &scriptedModel{generate: func(ctx context.Context, _ []*schema.Message) (*schema.Message, error) {
			<-ctx.Done()
			observed.Store(true)
			return nil, ctx.Err()
		}}
		err := Run(ctx, chat, queryInput(), nil, func(Event) error { return nil })
		if !errors.Is(err, context.DeadlineExceeded) || !observed.Load() {
			t.Fatalf("provider not canceled: %v", err)
		}
	})
	t.Run("unregistered tool", func(t *testing.T) {
		chat := &scriptedModel{generate: func(context.Context, []*schema.Message) (*schema.Message, error) {
			m := calls(1, "unknown")
			m.ToolCalls[0].Function.Name = "delete_product"
			return m, nil
		}}
		err := Run(context.Background(), chat, queryInput(), []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
			t.Error("unknown tool reached business service")
			return nil, nil
		})}, func(Event) error { return nil })
		if err == nil {
			t.Fatal("unregistered tool accepted")
		}
	})
}
