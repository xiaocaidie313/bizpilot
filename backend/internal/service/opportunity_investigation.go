package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Investigation tools reuse stored evidence. No paid collection is exposed to the model.
func (s *Service) opportunityInvestigationTools(shop uint) []inventory.Tool {
	return []inventory.Tool{
		{Name: "plan_opportunity_investigation", Label: "制定机会调查计划", Description: "在读取get_opportunity后，登记本轮待验证的经营假设与调查问题。计划进入运行记录，不执行行动；随后按结果调整查询，证据不足可以选择继续观察。", Parameters: toolSchema(`{"opportunity_id":{"type":"integer","minimum":1},"hypothesis":{"type":"string","maxLength":1000},"questions":{"type":"array","items":{"type":"string","maxLength":300},"minItems":1,"maxItems":5}}`, "opportunity_id", "hypothesis", "questions"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				OpportunityID uint     `json:"opportunity_id"`
				Hypothesis    string   `json:"hypothesis"`
				Questions     []string `json:"questions"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			if in.OpportunityID == 0 || strings.TrimSpace(in.Hypothesis) == "" || utf8.RuneCountInString(in.Hypothesis) > 1000 || len(in.Questions) < 1 || len(in.Questions) > 5 {
				return toolInputError(bad("请填写机会、待验证假设和1至5个调查问题"))
			}
			for _, q := range in.Questions {
				if strings.TrimSpace(q) == "" || utf8.RuneCountInString(q) > 300 {
					return toolInputError(bad("每个调查问题需为1至300字"))
				}
			}
			if _, e := s.repo.WithContext(ctx).GetOpportunity(shop, in.OpportunityID, false); e != nil {
				return toolResult(types.Response{}, e)
			}
			return toolResult(types.Response{Data: types.Map{"opportunity_id": in.OpportunityID, "hypothesis": in.Hypothesis, "questions": in.Questions, "status": "investigating", "next": "查询经营证据，对每个假设给出支持、反证或未知；优先比较推广现货、继续观察与采购验证"}}, nil)
		}},
		{Name: "get_opportunity_business_context", Label: "核对机会的经营证据", Description: "读取机会相关商品的两期成交、实际成本毛利、库存及已建档规格、待到货采购和历史反馈。每次最多3个关联商品，明确返回范围。以当前数据核验假设，不编造曝光、转化率、未来采购成本或补货日期。", Parameters: toolSchema(`{"opportunity_id":{"type":"integer","minimum":1},"product_ids":{"type":"array","items":{"type":"integer","minimum":1},"maxItems":3}}`, "opportunity_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				OpportunityID uint   `json:"opportunity_id"`
				ProductIDs    []uint `json:"product_ids"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			if in.OpportunityID == 0 || len(in.ProductIDs) > 3 {
				return toolInputError(bad("需指定机会，每次最多3个关联商品"))
			}
			result, e := s.GetOpportunity(ctx, shop, in.OpportunityID)
			if e != nil {
				return toolResult(types.Response{}, e)
			}
			o := result.Data.(types.OpportunityDetail)
			allowed := map[uint]types.RadarBusinessContext{}
			for _, p := range o.Dossier.Products {
				allowed[p.ProductID] = p
			}
			ids := in.ProductIDs
			if len(ids) == 0 {
				for _, p := range o.Dossier.Products {
					if len(ids) < 3 {
						ids = append(ids, p.ProductID)
					}
				}
			}
			rows := []types.Map{}
			seen := map[uint]bool{}
			e = s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
				for _, id := range ids {
					metrics, ok := allowed[id]
					if !ok || seen[id] {
						return bad("仅可核对本机会已关联且不重复的商品")
					}
					seen[id] = true
					product, err := productDetail(tx, shop, id)
					if err != nil {
						return err
					}
					purchases, page, err := tx.ListPurchaseOrders(shop, types.PurchaseFilter{Status: types.PurchaseOrdered, ProductID: id}, types.ListOptions{Page: 1, Size: 5, Sort: "id", Order: "desc"})
					if err != nil {
						return err
					}
					pending := []types.Map{}
					for _, p := range purchases {
						detail, err := tx.GetPurchaseOrder(shop, p.ID, false)
						if err != nil {
							return err
						}
						items := []types.PurchaseItem{}
						for _, item := range detail.Items {
							if item.ProductID == id {
								items = append(items, item)
							}
						}
						pending = append(pending, types.Map{"id": p.ID, "expected_at": p.ExpectedAt, "items": items})
					}
					rows = append(rows, types.Map{"product": product, "comparison": metrics, "pending_purchases": pending, "pending_purchase_total": page.Total})
				}
				return nil
			})
			if e != nil {
				return toolResult(types.Response{}, e)
			}
			history, e := s.DecisionHistory(ctx, shop, 0, 3)
			if e != nil {
				return toolResult(types.Response{}, e)
			}
			return toolResult(types.Response{Data: types.Map{"opportunity_id": o.ID, "as_of": o.Dossier.AsOf, "window": o.Dossier.Window, "profile": o.StoreProfile, "products": rows, "related_product_total": o.Dossier.RelatedProductCount, "returned_products": len(rows), "recent_shop_cases": history.Data, "checks": o.Dossier.Checks, "missing_metrics": []string{"商品曝光量未接入，不能判定曝光不足", "没有访问与点击数据，转化率未知", "未来采购报价、交期和推广因果效果待验证"}}}, nil)
		}},
		{Name: "search_external_events", Label: "检索已采集市场线索", Description: "按关键词检索本店已采集的最近最多200条外部候选，最多返回10条。不是全网实时搜索，不调用收费接口。发现更多相关依据或反证后，可读取get_topic_trend核对来源趋势。", Parameters: toolSchema(`{"keyword":{"type":"string","minLength":2,"maxLength":60}}`, "keyword"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Keyword string `json:"keyword"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			keyword := strings.ToLower(strings.TrimSpace(in.Keyword))
			if utf8.RuneCountInString(keyword) < 2 || utf8.RuneCountInString(keyword) > 60 {
				return toolInputError(bad("关键词长度2至60字"))
			}
			rows, e := s.repo.WithContext(ctx).RadarHotspots(shop)
			if e != nil {
				return toolResult(types.Response{}, e)
			}
			out := []types.RadarHotspot{}
			total := 0
			for _, h := range rows {
				if strings.Contains(strings.ToLower(h.Title+" "+h.Keyword), keyword) {
					total++
					if len(out) < 10 {
						out = append(out, h)
					}
				}
			}
			return toolResult(types.Response{Data: out, Meta: types.Map{"scope": "stored_recent_200_candidates", "matched_in_scope": total, "returned": len(out), "live_search": false}}, nil)
		}},
		{Name: "get_topic_trend", Label: "核对分来源趋势", Description: "读取指定机会已保存的分来源快照和趋势。不同平台、接口与关键词的热度各自比较；无外部来源则返回空，不代为采集。", Parameters: toolSchema(`{"opportunity_id":{"type":"integer","minimum":1}}`, "opportunity_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				ID uint `json:"opportunity_id"`
			}
			if e := decodeToolInput(raw, &in); e != nil {
				return toolInputError(e)
			}
			if in.ID == 0 {
				return toolInputError(bad("opportunity_id必填"))
			}
			r, e := s.GetOpportunity(ctx, shop, in.ID)
			if e != nil {
				return toolResult(types.Response{}, e)
			}
			o := r.Data.(types.OpportunityDetail)
			return toolResult(types.Response{Data: types.Map{"opportunity_id": o.ID, "sources": o.ExternalSources, "signal_active": o.SignalActive}}, nil)
		}},
	}
}
