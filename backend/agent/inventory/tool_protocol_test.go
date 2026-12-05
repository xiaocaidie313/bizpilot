package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

const rawDSML = `证据已齐，保存草稿。<｜｜DSML｜｜ calls><｜｜DSML｜｜ invoke name="create_decision_draft"><｜｜DSML｜｜ parameter name="title" string="true">观察验证\</｜｜DSML｜｜ parameter>\</｜｜DSML｜｜ invoke>\</｜｜DSML｜｜ calls>`

func TestToolProtocolTextGateSplitBoundaries(t *testing.T) {
	for _, text := range []string{rawDSML, `<|DSML|invoke name="x">`, `<tool_call name="x">`, `<｜tool_calls_begin｜>`} {
		for size := 1; size <= len(text); size++ {
			gate := publicTextGate{}
			public := ""
			for i := 0; i < len(text); i += size {
				public += gate.append(text[i:min(len(text), i+size)])
			}
			public += gate.finish()
			if !gate.blocked || strings.Contains(public, "<") {
				t.Fatalf("size=%d leaked %q", size, public)
			}
		}
	}
	for _, text := range []string{"库存3件，先观察。", "价格 < 100，库存 > 0", "先比较 <strong>已知事实</strong>", "DSML 是一种内部格式"} {
		gate := publicTextGate{}
		public := ""
		for _, r := range text {
			public += gate.append(string(r))
		}
		public += gate.finish()
		if gate.blocked || public != text {
			t.Fatalf("normal text changed: %q => %q", text, public)
		}
	}
}

func TestStreamingProtocolRecoveryUsesOnlyNativeCalls(t *testing.T) {
	requests, queries, rawAudits := 0, 0, 0
	chat := &recoveryModel{stream: func(_ context.Context, input []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
		requests++
		switch requests {
		case 1:
			chunks := []*schema.Message{}
			for _, r := range rawDSML {
				chunks = append(chunks, &schema.Message{Role: schema.Assistant, Content: string(r)})
			}
			return schema.StreamReaderFromArray(chunks), nil
		case 2:
			for _, m := range input {
				if HasToolProtocol(m.Content) {
					t.Error("malformed reply fed back as evidence")
				}
			}
			return schema.StreamReaderFromArray([]*schema.Message{calls(1, "native")}), nil
		default:
			return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, Content: "库存3件；本轮没有保存草稿。"}}), nil
		}
	}}
	request := queryInput()
	request.Trace = true
	request.Streaming = true
	public := ""
	err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
		queries++
		return json.RawMessage(`{"data":{"stock":3}}`), nil
	})}, func(e Event) error {
		if e.Type == "model_message" && HasToolProtocol(e.Message.Content) {
			rawAudits++
		}
		if e.Type == "delta" {
			if strings.Contains(e.Text, "<") {
				t.Error("raw marker exposed", e.Text)
			}
			public += e.Text
		}
		if e.Type == "replace" {
			public = e.Text
		}
		return nil
	})
	if err != nil || requests != 3 || queries != 1 || rawAudits != 1 || public != "库存3件；本轮没有保存草稿。" {
		t.Fatalf("requests=%d queries=%d audits=%d text=%q error=%v", requests, queries, rawAudits, public, err)
	}
}

func TestProtocolFailureCannotExecuteMixedCallsOrExceedRecoveryCap(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		requests, queries := 0, 0
		makeMessage := func() *schema.Message { requests++; m := calls(1, "unsafe"); m.Content = rawDSML; return m }
		chat := &recoveryModel{scriptedModel: &scriptedModel{generate: func(context.Context, []*schema.Message) (*schema.Message, error) { return makeMessage(), nil }}, stream: func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
			return schema.StreamReaderFromArray([]*schema.Message{makeMessage()}), nil
		}}
		request := queryInput()
		request.Trace = true
		request.Streaming = streaming
		err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
			queries++
			return json.RawMessage(`{}`), nil
		})}, func(Event) error { return nil })
		if !errors.Is(err, ErrToolProtocol) || requests != 2 || queries != 0 {
			t.Fatalf("stream=%t requests=%d queries=%d err=%v", streaming, requests, queries, err)
		}
	}
}

func TestFourthRequestProtocolFailureDoesNotOpenFifthRequest(t *testing.T) {
	requests, queries := 0, 0
	chat := &recoveryModel{stream: func(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
		requests++
		if requests == 4 {
			return schema.StreamReaderFromArray([]*schema.Message{{Role: schema.Assistant, Content: rawDSML}}), nil
		}
		return schema.StreamReaderFromArray([]*schema.Message{calls(1, "stock")}), nil
	}}
	request := queryInput()
	request.Limits = Limits{ModelRequests: 4, ToolCalls: 8}
	request.Trace = true
	request.Streaming = true
	err := Run(context.Background(), chat, request, []Tool{stockTool(func(context.Context, json.RawMessage) (json.RawMessage, error) {
		queries++
		return json.RawMessage(`{}`), nil
	})}, func(Event) error { return nil })
	if !errors.Is(err, ErrToolProtocol) || requests != 4 || queries != 3 {
		t.Fatalf("requests=%d queries=%d error=%v", requests, queries, err)
	}
}
