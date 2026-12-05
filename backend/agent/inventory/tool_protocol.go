package inventory

import (
	"errors"
	"regexp"
	"strings"
)

var ErrToolProtocol = errors.New("model emitted tool protocol as answer text")

// Text is never a dispatch format. Even well-formed DSML must be resubmitted
// through the provider's native tool_calls and the normal tool/evidence guards.
var toolProtocolMarker = regexp.MustCompile(`(?i)<\s*[/\\]*\s*(?:[|｜]+|tool_calls?\b|function_calls\b)`)

func HasToolProtocol(text string) bool { return toolProtocolMarker.MatchString(text) }

// Hold an unfinished '<...' suffix so markers split across stream chunks never
// leak. Normal answer deltas still stream immediately. Raw chunks remain audited.
type publicTextGate struct {
	pending string
	blocked bool
}

func (g *publicTextGate) append(text string) string {
	if g.blocked {
		return ""
	}
	g.pending += text
	if HasToolProtocol(g.pending) {
		g.blocked = true
		g.pending = ""
		return ""
	}
	end := len(g.pending)
	if start := strings.LastIndex(g.pending, "<"); start >= 0 && !strings.Contains(g.pending[start:], ">") {
		end = start
	}
	public := g.pending[:end]
	g.pending = g.pending[end:]
	return public
}

func (g *publicTextGate) finish() string {
	if g.blocked {
		return ""
	}
	text := g.pending
	g.pending = ""
	return text
}

func (s *runState) reserveResponseRecovery() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.modelRequests >= s.executionLimits().ModelRequests || s.emptyRecoveryUsed {
		return false
	}
	s.emptyRecoveryUsed = true
	return true
}

const toolProtocolRecovery = "上次模型把内部工具调用标记写进了正文，那些文本没有执行，也不构成保存成功。复用本轮已取得的真实工具依据；如预算允许且仍需保存，仅通过API原生tool_calls调用已注册的create_decision_draft，严格使用其JSON Schema。必需字段为product_id、problem、recommendation、risks、expected_units、evaluation_days；观察方案action_kind=observe且quantity=0，补齐hypothesis、steps、stop_conditions。不要使用title、target_units、observation_days、target_metric、promotion_spend、budget_amount或note等未支持字段。不重复已完成的查询。若工具已禁用或依据不足，明确说明尚未保存及下一步，不输出DSML/XML或伪造执行成功。"
