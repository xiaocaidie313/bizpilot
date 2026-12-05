package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"fmt"
	"github.com/cloudwego/eino/compose"
	"strconv"
)

func (s *Service) DecisionHistory(ctx context.Context, shop, product uint, limit int) (types.Response, error) {
	if limit < 1 || limit > 10 {
		return types.Response{}, bad("历史决策最多10项")
	}
	tx := s.repo.WithContext(ctx)
	rows, page, err := tx.ListDecisions(shop, product, "", types.ListOptions{Page: 1, Size: int64(limit), Sort: "id", Order: "desc"})
	if err != nil {
		return types.Response{}, err
	}
	out := []types.Map{}
	for _, d := range rows {
		feedback, e := tx.DecisionFeedback(shop, d.ID)
		if e != nil {
			return types.Response{}, e
		}
		var latest any = nil
		if len(feedback) > 0 {
			f := feedback[0]
			latest = types.Map{"feedback_id": f.ID, "interim": f.Interim, "actual_outcome": rawJSON(f.ActualOutcomeJSON), "evaluation": rawJSON(f.EvaluationJSON), "created_at": f.CreatedAt}
		}
		out = append(out, types.Map{"id": d.ID, "product_id": d.ProductID, "sku_id": d.SKUID, "problem": d.Problem, "recommendation": clipped(d.Recommendation, 500), "action_kind": decisionKind(d.DecisionProposal), "hypothesis": d.Hypothesis, "steps": d.Steps, "stop_conditions": d.StopConditions, "status": d.Status, "source": d.Source, "latest_feedback": latest, "created_at": d.CreatedAt})
	}
	return types.Response{Data: out, Pagination: &page, Meta: decisionMeta()}, nil
}
func (s *Service) recentDecisionContext(ctx context.Context, shop uint) (string, error) {
	res, err := s.DecisionHistory(ctx, shop, 0, 3)
	if err != nil {
		return "", err
	}
	raw, _ := json.Marshal(res.Data)
	if len(raw) > 6000 {
		return "\n历史决策可通过get_decision_history查询；不要把旧建议视为当前授权。", nil
	}
	return "\n最近经营决策及反馈（历史案例，仅供比较，不构成当前行动授权）：" + string(raw), nil
}
func (s *Service) decisionTools(shop, conversation uint) []inventory.Tool {
	return []inventory.Tool{
		{Name: "get_decision_history", Label: "历史经营决策与反馈", Description: "读取本店最近决策、当时建议和最新反馈，可按product_id筛选，默认3、最多10项。历史结果只作案例，不证明因果，也不是当前采购授权。", Parameters: toolSchema(`{"product_id":{"type":"integer","minimum":1},"limit":{"type":"integer","minimum":1,"maximum":10}}`), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Product uint `json:"product_id"`
				Limit   *int `json:"limit"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			limit := 3
			if in.Limit != nil {
				limit = *in.Limit
			}
			return toolResult(s.DecisionHistory(ctx, shop, in.Product, limit))
		}},
		{Name: "get_decision", Label: "经营决策依据与评估", Description: "读取本店decision_id的建议、风险、生成时基线/证据、参数版本、当前预算门槛、情景假设、人工决定、实际行动记录和评估。owner_recorded不代表系统已代为下单；实际毛利仍可能未知。", Parameters: toolSchema(`{"decision_id":{"type":"integer","minimum":1}}`, "decision_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				ID uint `json:"decision_id"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			if in.ID == 0 {
				return toolInputError(bad("decision_id必填"))
			}
			return toolResult(s.GetDecision(ctx, shop, in.ID))
		}},
		{Name: "create_decision_draft", Label: "保存经营建议草稿", Description: "按用户要求保存pending待审核方案，不接受、执行或改库存。核对商品/规格、机会与反证、销量、预算和在途，缺项列风险。支持restock/promote_existing/observe；非采购必填hypothesis/steps/stop_conditions且quantity=0，无曝光不算转化率。未知金额含推广支出留null。按本工具schema填写product_id/problem/recommendation/risks/expected_units/evaluation_days；勿用情景字段title/target_units/observation_days/promotion_spend/budget_amount/note。", Parameters: toolSchema(`{"action_kind":{"type":"string","enum":["restock","promote_existing","observe"]},"hypothesis":{"type":"string","maxLength":1000},"steps":{"type":"array","items":{"type":"string","maxLength":500},"maxItems":10},"stop_conditions":{"type":"array","items":{"type":"string","maxLength":500},"maxItems":10},"product_id":{"type":"integer","minimum":1},"sku_id":{"type":"integer","minimum":1},"opportunity_id":{"type":"integer","minimum":1},"problem":{"type":"string","maxLength":1000},"recommendation":{"type":"string","maxLength":3000},"risks":{"type":"array","items":{"type":"string"},"maxItems":10},"expected_units":{"type":"integer","minimum":1},"evaluation_days":{"type":"integer","minimum":1,"maximum":90},"quantity":{"type":"integer","minimum":0}}`, "product_id", "problem", "recommendation", "risks", "expected_units", "evaluation_days"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				ActionKind     string   `json:"action_kind"`
				Hypothesis     string   `json:"hypothesis"`
				Steps          []string `json:"steps"`
				StopConditions []string `json:"stop_conditions"`
				ProductID      uint     `json:"product_id"`
				SKUID          *uint    `json:"sku_id"`
				OpportunityID  *uint    `json:"opportunity_id"`
				Problem        string   `json:"problem"`
				Recommendation string   `json:"recommendation"`
				Risks          []string `json:"risks"`
				ExpectedUnits  int      `json:"expected_units"`
				EvaluationDays int      `json:"evaluation_days"`
				Quantity       int      `json:"quantity"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			runID, ok := ctx.Value(activeAgentRunKey{}).(uint)
			if !ok {
				return toolInputError(bad("草稿需关联持久化运行"))
			}
			call := compose.GetToolCallID(ctx)
			if call == "" {
				return toolInputError(bad("草稿缺少工具调用标识"))
			}
			proposal := types.DecisionProposal{ActionKind: in.ActionKind, Hypothesis: in.Hypothesis, Steps: in.Steps, StopConditions: in.StopConditions, ProductID: in.ProductID, SKUID: in.SKUID, OpportunityID: in.OpportunityID, Problem: in.Problem, Recommendation: in.Recommendation, Risks: in.Risks, ExpectedUnits: in.ExpectedUnits, EvaluationDays: in.EvaluationDays, Quantity: in.Quantity}
			var result types.DecisionRecord
			err := s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
				c, e := tx.GetConversation(shop, conversation, true)
				if e != nil {
					return e
				}
				r, e := tx.GetAgentRun(shop, runID)
				if e != nil {
					return e
				}
				if c.ActiveRunID == nil || *c.ActiveRunID != runID || r.Status != "running" {
					return context.Canceled
				}
				result, e = createDecision(tx, shop, proposal, "agent_draft", &runID, call)
				return e
			})
			return toolResult(types.Response{Data: result, Meta: types.Map{"requires_owner_review": true, "missing_fields": decisionMissing(result), "detail_path": fmt.Sprintf("/decisions?decision_id=%s", strconv.FormatUint(uint64(result.ID), 10))}}, err)
		}},
	}
}
