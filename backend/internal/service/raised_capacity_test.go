package service

import (
	"bizpilot/agent/inventory"
	"testing"
	"time"
)

func TestLocalRaisedInvestigationBudgets(t *testing.T) {
	for key, value := range map[string]string{"AGENT_CONTEXT_BUDGET": "262144", "BIZPILOT_AGENT_MODEL_REQUESTS": "16", "BIZPILOT_AGENT_TOOL_CALLS": "32", "BIZPILOT_AGENT_TIMEOUT": "600s", "BIZPILOT_AGENT_OUTPUT_TOKENS": "16384", "BIZPILOT_AGENT_RECOVERY_OUTPUT_TOKENS": "16384"} {
		t.Setenv(key, value)
	}
	if s := New(nil); s.contextBudget != 262144 {
		t.Fatal("configured context budget not applied", s.contextBudget)
	}
	limits, err := inventory.LimitsFromEnv()
	if err != nil || limits.ModelRequests != 16 || limits.ToolCalls != 32 || limits.Timeout != 10*time.Minute || limits.OutputTokens != 16384 {
		t.Fatal(limits, err)
	}
}
