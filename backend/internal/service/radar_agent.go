package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"strconv"
)

func (s *Service) radarTools(shop uint) []inventory.Tool {
	return []inventory.Tool{
		{Name: "get_radar_topic", Label: "读取手工趋势记录", Description: "只读本店手工主题、固定口径、来源和历史观测。记录未核验，不采集或调用收费API。", Parameters: toolSchema(`{"topic_id":{"type":"integer","minimum":1}}`, "topic_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				ID uint `json:"topic_id"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			if in.ID == 0 {
				return toolInputError(bad("topic_id必填"))
			}
			return toolResult(s.GetRadarTopic(ctx, shop, in.ID))
		}},
		{Name: "preview_opportunity_simulation", Label: "比较当前情景假设", Description: "只读比较机会的采购情景，不保存或执行。金额单位分。沿用页面simulation假设并按用户要求修改，缺值不编造。", Parameters: toolSchema(`{"opportunity_id":{"type":"integer","minimum":1},"product_id":{"type":"integer","minimum":1},"sku_id":{"type":"integer","minimum":1},"strategy":{"type":"string","enum":["purchase_simulation","observe_existing"]},"quantity":{"type":"integer","minimum":0,"maximum":100000000},"unit_cost":{"type":"integer","minimum":0},"sale_price":{"type":"integer","minimum":0},"budget_max":{"type":"integer","minimum":0},"target_units":{"type":"integer","minimum":1},"observation_days":{"type":"integer","minimum":1,"maximum":90},"assumed_sell_bps":{"type":"integer","minimum":0,"maximum":10000}}`, "opportunity_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				OpportunityID uint `json:"opportunity_id"`
				types.SimulationAdjustment
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			if in.OpportunityID == 0 {
				return toolInputError(bad("opportunity_id必填"))
			}
			return toolResult(s.PreviewOpportunitySimulation(ctx, shop, in.OpportunityID, in.SimulationAdjustment))
		}},
		{Name: "prepare_opportunity_simulation", Label: "准备机会验证方案", Description: "只读准备本店机会验证方案：真实成交、同规格现货和在途、历史收货价、店主资金约束；优先零投入观察，采购提供三档假设与缺项。历史成本不代表当前报价，售罄率不是预测。不会审批或执行；店主在机会详情审阅调整。", Parameters: toolSchema(`{"opportunity_id":{"type":"integer","minimum":1}}`, "opportunity_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				ID uint `json:"opportunity_id"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			if in.ID == 0 {
				return toolInputError(bad("opportunity_id必填"))
			}
			return toolResult(s.PreviewOpportunitySimulation(ctx, shop, in.ID, types.SimulationAdjustment{}))
		}},
		{Name: "query_opportunities", Label: "机会雷达查询", Description: "只读本店机会摘要，默认10、最多20项。内部畅销/增长、外部API热点/手工趋势分开；用get_opportunity查证据反证。规则初评不代表授权或销量预测。", Parameters: toolSchema(`{"status":{"type":"string"},"origin":{"type":"string","enum":["internal","external"]},"tier":{"type":"string","enum":["watch","established"]},"page":{"type":"integer","minimum":1},"page_size":{"type":"integer","minimum":1,"maximum":20}}`), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Status string `json:"status"`
				Origin string `json:"origin"`
				Tier   string `json:"tier"`
				Page   *int   `json:"page"`
				Size   *int   `json:"page_size"`
			}
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			q := types.Query{"status": {in.Status}, "origin": {in.Origin}, "tier": {in.Tier}, "page_size": {"10"}}
			if in.Page != nil {
				q["page"] = []string{strconv.Itoa(*in.Page)}
			}
			if in.Size != nil {
				if *in.Size < 1 || *in.Size > 20 {
					return toolInputError(bad("page_size支持1至20"))
				}
				q["page_size"] = []string{strconv.Itoa(*in.Size)}
			}
			return toolResult(s.ListOpportunities(ctx, shop, q))
		}},
		{Name: "get_opportunity", Label: "机会依据与验证任务", Description: "只读本店机会最新信号、匹配理由、支持/反证、关联任务、资金约束。external_trend为未核验手工记录；external_hotspot含dossier经营证据和各来源快照。watch是线索，signal_active=false是过时信号。热度不等于需求，须结合成本毛利和店铺约束核实，不预测成功率，不采集或执行行动。", Parameters: toolSchema(`{"opportunity_id":{"type":"integer","minimum":1}}`, "opportunity_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				ID uint `json:"opportunity_id"`
			}
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			if in.ID == 0 {
				return toolInputError(bad("opportunity_id必填"))
			}
			r, e := s.GetOpportunity(ctx, shop, in.ID)
			if e == nil {
				v := r.Data.(types.OpportunityDetail)
				v.ActionPlans = []types.DecisionRecord{}
				r.Data = v
			}
			return toolResult(r, e)
		}},
	}
}
