package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/cloudwego/eino/schema"
	"os"
	"strings"
	"testing"
)

func TestDynamicContextFoldsHistoryButKeepsCurrentToolPairs(t *testing.T) {
	old := `{"data":{"rows":["` + strings.Repeat("旧依据", 4000) + `"]}}`
	current := `{"data":{"gross_profit":null,"stock":20,"risks":["交期未知"]}}`
	input := []*schema.Message{schema.SystemMessage("权限与预算不能改变"), schema.UserMessage("历史目标"), {Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "old", Function: schema.FunctionCall{Name: "get_product"}}}}, {Role: schema.Tool, ToolCallID: "old", Content: old}, schema.AssistantMessage("历史答案", nil), schema.UserMessage("请调查当前商品"), {Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "current", Function: schema.FunctionCall{Name: "get_product"}}}}, {Role: schema.Tool, ToolCallID: "current", Content: current}}
	out, changed, err := compactModelInput(input, 6000, 7)
	if err != nil || !changed || messageBytes(out) > 6000 {
		t.Fatal("history not folded", err, messageBytes(out))
	}
	if input[3].Content != old || out[len(out)-1].Content != current || out[len(out)-2].ToolCalls[0].ID != "current" {
		t.Fatal("original evidence or current call pair changed")
	}
	if out[0].Content != input[0].Content {
		t.Fatal("system permissions changed")
	}
}
func TestProjectionPreservesUnknownsCountersAndExactNumbers(t *testing.T) {
	value := map[string]any{"data": map[string]any{"gross_profit": nil, "budget": 0, "large_number": json.Number("9007199254740993"), "evidence": []any{map[string]any{"kind": "support", "text": strings.Repeat("说明", 5000)}, map[string]any{"kind": "counter", "text": "已有滞销反证，不可忽略"}}, "risks": []string{"未知采购成本", "退款未核验"}}}
	raw, _ := json.Marshal(value)
	content := string(raw)
	out := projectToolContent(content, "source-call", 9, 1, 100)
	if !strings.Contains(out, `"gross_profit":null`) || !strings.Contains(out, `"budget":0`) || !strings.Contains(out, "9007199254740993") || !strings.Contains(out, "已有滞销反证，不可忽略") || !strings.Contains(out, "未知采购成本") || !strings.Contains(out, `"run_id":9`) || !strings.Contains(out, `"tool_call_id":"source-call"`) {
		t.Fatal("projection lost critical semantics", out)
	}
	if string(raw) != content {
		t.Fatal("original result changed")
	}
}
func TestCompactionBeforeEveryProviderRequest(t *testing.T) {
	huge := `{"data":{"notes":"` + strings.Repeat("很长的商品说明", 5000) + `","gross_profit":null,"risks":["预算仍未知"]}}`
	calls := 0
	chat := &scriptedModel{generate: func(_ context.Context, messages []*schema.Message) (*schema.Message, error) {
		calls++
		if messageBytes(messages) > 5000 {
			t.Fatal("oversized provider request", messageBytes(messages))
		}
		if calls == 1 {
			return &schema.Message{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "large", Function: schema.FunctionCall{Name: "get_inventory_summary", Arguments: `{}`}}}}, nil
		}
		if !strings.Contains(messages[len(messages)-1].Content, "_model_projection") {
			t.Fatal("tool result was not projected")
		}
		return schema.AssistantMessage("成本与预算未知，先核对原始依据。", nil), nil
	}}
	request := queryInput()
	request.InputBudget = 5000
	request.RunID = 11
	var originalRecorded bool
	err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) { return json.RawMessage(huge), nil })}, func(e Event) error {
		if e.Type == "tool_result" {
			originalRecorded = string(e.Result) == huge
		}
		return nil
	})
	if err != nil || calls != 2 || !originalRecorded {
		t.Fatal("live compaction failed or audit result changed", calls, originalRecorded, err)
	}
}
func TestCannotShrinkRequiredInstructionsAway(t *testing.T) {
	_, _, err := compactModelInput([]*schema.Message{schema.SystemMessage(strings.Repeat("必须保留的权限", 1000)), schema.UserMessage("查数")}, 500, 1)
	if !errors.Is(err, ErrContextBudget) {
		t.Fatal("necessary instructions silently removed", err)
	}
}

// Optional local replay uses only previously stored messages, never a provider.
func TestObservedConversationCompaction(t *testing.T) {
	path := os.Getenv("BIZPILOT_OBSERVED_CONTEXT")
	if path == "" {
		t.Skip("optional private replay")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var messages []*schema.Message
	if err = json.Unmarshal(raw, &messages); err != nil {
		t.Fatal(err)
	}
	messages = append([]*schema.Message{schema.SystemMessage(strings.Repeat("经营权限与规则。", 400))}, messages...)
	before := messageBytes(messages)
	out, changed, err := compactModelInput(messages, 30000, 4)
	if err != nil || messageBytes(out) > 30000 {
		t.Fatal("observed replay failed", err)
	}
	t.Logf("original_bytes=%d projected_bytes=%d compacted=%t", before, messageBytes(out), changed)
}
