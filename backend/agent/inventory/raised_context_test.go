package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/cloudwego/eino/schema"
	"strings"
	"testing"
)

func TestRaisedContextBudgetKeepsFullCounterEvidence(t *testing.T) {
	risk := strings.Repeat("需要完整保留的反证。", 6000)
	for _, budget := range []int{98304, 262144} {
		t.Run(fmt.Sprint(budget), func(t *testing.T) {
			requests := 0
			chat := &scriptedModel{generate: func(_ context.Context, input []*schema.Message) (*schema.Message, error) {
				requests++
				if requests == 1 {
					return calls(1, "read"), nil
				}
				if !strings.Contains(input[len(input)-1].Content, risk) {
					t.Error("counter-evidence was dropped")
				}
				return &schema.Message{Role: schema.Assistant, Content: "完整反证已核对，仍需店主审核。"}, nil
			}}
			request := queryInput()
			request.InputBudget = budget
			err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
				raw, _ := json.Marshal(map[string]any{"data": map[string]any{"risks": []string{risk}}})
				return raw, nil
			})}, func(Event) error { return nil })
			if budget == 98304 {
				if !errors.Is(err, ErrContextBudget) || requests != 1 {
					t.Fatal(requests, err)
				}
			} else if err != nil || requests != 2 {
				t.Fatal(requests, err)
			}
		})
	}
}
