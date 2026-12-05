package service

import (
	"bizpilot/agent/inventory"
	"github.com/cloudwego/eino/schema"
	"testing"
)

func TestDefaultContextHasRoomForInvestigationEvidence(t *testing.T) {
	t.Setenv("AGENT_CONTEXT_BUDGET", "")
	s := New(nil)
	tools := s.conversationTools(1, 1)
	system := estimateMessages([]*schema.Message{schema.SystemMessage(inventory.Instructions(inventory.Request{}, tools))})
	remaining := s.contextBudget - toolDefinitionSize(tools) - 4096 - system
	t.Logf("budget_bytes=%d tools=%d tool_schema_bytes=%d system_bytes=%d room_for_history_and_results=%d", s.contextBudget, len(tools), toolDefinitionSize(tools), system, remaining)
	if remaining < 65536 {
		t.Fatalf("registered tools leave too little room for multi-step investigation: %d bytes", remaining)
	}
}
