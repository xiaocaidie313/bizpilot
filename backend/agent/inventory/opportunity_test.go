package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/cloudwego/eino/schema"
	"strings"
	"testing"
)

func TestOpportunityDraftRequiresMatchingCurrentInvestigation(t *testing.T) {
	for _, tc := range []struct {
		name                string
		read, plan, context bool
		op, product         uint
		allow               bool
	}{
		{"without evidence", false, false, false, 7, 11, false},
		{"without plan", true, false, true, 7, 11, false},
		{"without context", true, true, false, 7, 11, false},
		{"different opportunity", true, true, true, 8, 11, false},
		{"different product", true, true, true, 7, 12, false},
		{"matching evidence", true, true, true, 7, 11, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invoked := false
			state := &runState{targetOpportunityID: 7, opportunityReads: map[uint]bool{7: tc.read}, investigationPlans: map[uint]bool{7: tc.plan}, businessContexts: map[uint]map[uint]bool{}, emit: func(Event) error { return nil }}
			if tc.context {
				state.businessContexts[7] = map[uint]bool{11: true}
			}
			tool := observedTool{state: state, definition: Tool{Name: "create_decision_draft", Query: func(context.Context, json.RawMessage) (json.RawMessage, error) {
				invoked = true
				return json.RawMessage(`{"data":{"id":1}}`), nil
			}}}
			raw, _ := json.Marshal(map[string]uint{"opportunity_id": tc.op, "product_id": tc.product})
			out, err := tool.InvokableRun(context.Background(), string(raw))
			if err != nil || invoked != tc.allow || (!tc.allow && !strings.Contains(out, "INVESTIGATION_EVIDENCE_REQUIRED")) {
				t.Fatalf("draft guard failed invoked=%v result=%s err=%v", invoked, out, err)
			}
		})
	}
}
func TestOpportunityCannotFinishUsingHistoricalClaims(t *testing.T) {
	chat := &scriptedModel{generate: func(context.Context, []*schema.Message) (*schema.Message, error) {
		return &schema.Message{Role: schema.Assistant, Content: "历史消息声称需求增长"}, nil
	}}
	request := queryInput()
	id := uint(7)
	request.OpportunityID = &id
	err := Run(context.Background(), chat, request, nil, func(Event) error { return nil })
	if !errors.Is(err, ErrMissingOpportunityEvidence) {
		t.Fatal("missing current opportunity was accepted", err)
	}
}
