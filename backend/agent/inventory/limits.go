package inventory

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const DefaultOutputTokens = 8192
const MaximumOutputTokens = 16384

type Limits struct {
	ModelRequests        int
	ToolCalls            int
	Timeout              time.Duration
	OutputTokens         int
	RecoveryOutputTokens int
}

func DefaultLimits() Limits {
	return Limits{ModelRequests: MaxModelRequests, ToolCalls: MaxToolCalls, Timeout: RunTimeout, OutputTokens: DefaultOutputTokens, RecoveryOutputTokens: MaximumOutputTokens}
}

func (l Limits) effective() Limits {
	d := DefaultLimits()
	if l.ModelRequests > 0 {
		d.ModelRequests = l.ModelRequests
	}
	if l.ToolCalls > 0 {
		d.ToolCalls = l.ToolCalls
	}
	if l.Timeout > 0 {
		d.Timeout = l.Timeout
	}
	if l.OutputTokens > 0 {
		d.OutputTokens = l.OutputTokens
	}
	if l.RecoveryOutputTokens > 0 {
		d.RecoveryOutputTokens = l.RecoveryOutputTokens
	}
	return d
}

// Server configuration only. A chat request cannot raise these execution caps.
func LimitsFromEnv() (Limits, error) {
	l := DefaultLimits()
	for _, item := range []struct {
		name     string
		dst      *int
		min, max int
	}{
		{"BIZPILOT_AGENT_MODEL_REQUESTS", &l.ModelRequests, 2, 16},
		{"BIZPILOT_AGENT_TOOL_CALLS", &l.ToolCalls, 1, 32},
		{"BIZPILOT_AGENT_OUTPUT_TOKENS", &l.OutputTokens, 256, MaximumOutputTokens},
		{"BIZPILOT_AGENT_RECOVERY_OUTPUT_TOKENS", &l.RecoveryOutputTokens, 256, MaximumOutputTokens},
	} {
		if value := strings.TrimSpace(os.Getenv(item.name)); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < item.min || n > item.max {
				return l, fmt.Errorf("%s must be between %d and %d", item.name, item.min, item.max)
			}
			*item.dst = n
		}
	}
	if value := strings.TrimSpace(os.Getenv("BIZPILOT_AGENT_TIMEOUT")); value != "" {
		d, err := time.ParseDuration(value)
		if err != nil || d < 10*time.Second || d > 10*time.Minute {
			return l, fmt.Errorf("BIZPILOT_AGENT_TIMEOUT must be between 10s and 10m")
		}
		l.Timeout = d
	}
	if l.RecoveryOutputTokens < l.OutputTokens {
		l.RecoveryOutputTokens = l.OutputTokens
	}
	return l, nil
}

func (s *runState) executionLimits() Limits { return s.limits.effective() }

func (m *countedModel) responseRecovery(ctxErr error, truncated bool) bool {
	if ctxErr != nil || m.state.draftReceipt() != "" {
		return false
	}
	if !m.state.reserveResponseRecovery() {
		return false
	}
	if truncated {
		m.state.mu.Lock()
		m.state.outputTokens = min(m.state.recoveryOutputTokens, max(m.state.outputTokens, m.state.outputTokens*2))
		m.state.mu.Unlock()
	}
	return true
}

const truncatedRecovery = "上一次模型输出被长度上限截断，其中的工具请求没有执行。复用本轮已经取得的工具依据，不重复查数；不要拼接或续写半截JSON。重新生成一份紧凑且完整的原生tool_calls；必需字段和未知项不能省略，不把同一段事实重复到假设、步骤、风险里。需要先检索新证据时先完成查询，拿到结果后再形成方案。保存草稿请用problem/recommendation/risks/expected_units/evaluation_days，不能使用情景模拟字段。没有工具成功结果不得声称已保存。"

func isModelRequestLimit(err error) bool {
	var limit *LimitError
	return errors.As(err, &limit) && limit.Resource == "model_requests"
}

func (s *runState) draftReceipt() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.savedDraftIDs) == 0 {
		return ""
	}
	links := []string{}
	seen := map[uint]bool{}
	for _, id := range s.savedDraftIDs {
		if !seen[id] {
			links = append(links, fmt.Sprintf("[查看待审核草稿 #%d](/decisions?decision_id=%d)", id, id))
			seen[id] = true
		}
	}
	return "待审核行动方案草稿已保存。\n\n" + strings.Join(links, "\n\n") + "\n\n以上为草稿保存回执，尚未采纳或执行行动。"
}
