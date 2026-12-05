package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
	"strings"
	"testing"
)

func TestSavedDraftReceiptSurvivesContextBudget(t *testing.T) {
	for _, saved := range []bool{false, true} {
		t.Run(fmt.Sprint(saved), func(t *testing.T) {
			requests, saves := 0, 0
			chat := &recoveryModel{stream: func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
				requests++
				if requests > 1 {
					return nil, errors.New("oversized context reached provider")
				}
				return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "save", Type: "function", Function: schema.FunctionCall{Name: "create_decision_draft", Arguments: `{}`}}}}}), nil
			}}
			request := queryInput()
			request.Trace = true
			request.Streaming = true
			request.InputBudget = 16000
			savesResult := func(context.Context, json.RawMessage) (json.RawMessage, error) {
				saves++
				status := "pending"
				id := 19
				if !saved {
					status = "rejected"
					id = 0
				}
				raw, _ := json.Marshal(map[string]any{"data": map[string]any{"id": id, "status": status, "risks": []string{strings.Repeat("不得省略的经营风险", 6000)}}})
				return raw, nil
			}
			final := ""
			err := Run(context.Background(), chat, request, []Tool{{Name: "create_decision_draft", Parameters: &jsonschema.Schema{Type: "object"}, Query: savesResult}}, func(e Event) error {
				if e.Type == "replace" {
					final = e.Text
				}
				return nil
			})
			if requests != 1 || saves != 1 {
				t.Fatal(requests, saves, err)
			}
			if saved {
				if err != nil || !strings.Contains(final, "decision_id=19") {
					t.Fatal("confirmed draft did not produce receipt", final, err)
				}
			} else {
				if !errors.Is(err, ErrContextBudget) || final != "" {
					t.Fatal("unconfirmed draft produced success", final, err)
				}
			}
		})
	}
}
