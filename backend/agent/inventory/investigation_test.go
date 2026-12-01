package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
)

func TestInvestigationRequiresCurrentTargetProduct(t *testing.T) {
	for _, test := range []struct {
		name       string
		query      bool
		returnedID uint
		wantError  bool
	}{
		{"current target evidence", true, 7, false},
		{"other product evidence", true, 8, true},
		{"answer without lookup", false, 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			chat := &scriptedModel{generate: func(_ context.Context, messages []*schema.Message) (*schema.Message, error) {
				requests++
				if !strings.Contains(messages[0].Content, "商品 #7") {
					t.Fatal("investigation identity missing from system context")
				}
				if test.query && requests == 1 {
					return &schema.Message{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "target-7", Type: "function", Function: schema.FunctionCall{Name: "get_product", Arguments: `{"product_id":7}`}}}}, nil
				}
				if test.query && !strings.Contains(messages[len(messages)-1].Content, `"stock":20`) {
					t.Fatal("latest stock was not fed back to model")
				}
				return &schema.Message{Role: schema.Assistant, Content: "商品当前库存20件，原低库存信号已变化。"}, nil
			}}
			request := queryInput()
			request.Investigation = &Investigation{ProductID: 7, Kind: "low_stock", Threshold: 10}
			var delivered bool
			err := Run(context.Background(), chat, request, []Tool{{Name: "get_product", Label: "商品详情", Description: "当前商品库存", Parameters: &jsonschema.Schema{Type: "object"}, Query: func(context.Context, json.RawMessage) (json.RawMessage, error) {
				return json.RawMessage(fmt.Sprintf(`{"data":{"id":%d,"stock":20}}`, test.returnedID)), nil
			}}}, func(event Event) error {
				if event.Type == "replace" {
					delivered = true
				}
				return nil
			})
			if test.wantError {
				if !errors.Is(err, ErrMissingProductEvidence) || delivered {
					t.Fatalf("unsupported answer delivered: %v", err)
				}
			} else if err != nil || !delivered {
				t.Fatalf("valid investigation failed: %v", err)
			}
		})
	}
}
