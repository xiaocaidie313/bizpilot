package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

func validDecisionStatus(v string) bool {
	return v == "pending" || v == "accepted" || v == "rejected" || v == "executed" || v == "canceled" || v == "evaluated"
}
func decisionKind(d types.DecisionProposal) string {
	if d.ActionKind == "" {
		return "restock"
	}
	return d.ActionKind
}
func validateDecision(in *types.DecisionProposal) error {
	kind := decisionKind(*in)
	if kind == "restock" && in.PlannedSpend != nil {
		return bad("采购验证使用采购数量与进价，不另填推广预计支出")
	}
	if kind != "restock" && kind != "promote_existing" && kind != "observe" {
		return bad("行动类型仅支持采购验证、推广现货或继续观察")
	}
	if utf8.RuneCountInString(in.Hypothesis) > 1000 || len(in.Steps) > 10 || len(in.StopConditions) > 10 {
		return bad("经营假设最多1000字，执行事项及停止条件各最多10条")
	}
	for _, group := range [][]string{in.Steps, in.StopConditions} {
		for _, step := range group {
			if strings.TrimSpace(step) == "" || utf8.RuneCountInString(step) > 500 {
				return bad("每项行动或停止条件需填写1至500字")
			}
		}
	}
	if kind != "restock" && (in.Quantity != 0 || in.UnitCost != nil || in.SalePrice != nil) {
		return bad("推广与观察方案不包含采购参数，请清空采购数量、进价及售价")
	}
	if kind != "restock" && (strings.TrimSpace(in.Hypothesis) == "" || len(in.Steps) == 0 || len(in.StopConditions) == 0) {
		return bad("请补齐待验证假设、执行事项和停止条件")
	}

	if in.Risks == nil {
		in.Risks = []string{}
	}
	in.Problem = strings.TrimSpace(in.Problem)
	in.Recommendation = strings.TrimSpace(in.Recommendation)
	if in.ProductID == 0 || in.Problem == "" || utf8.RuneCountInString(in.Problem) > 1000 || in.Recommendation == "" || utf8.RuneCountInString(in.Recommendation) > 3000 || len(in.Risks) > 10 || in.ExpectedUnits < 1 || in.ExpectedUnits > 100000000 || in.EvaluationDays < 1 || in.EvaluationDays > 90 || in.Quantity < 0 || in.Quantity > 100000000 {
		return bad("决策对象、问题、建议、目标或观察期无效")
	}
	for _, v := range in.Risks {
		if utf8.RuneCountInString(v) > 500 {
			return bad("每条风险最多500字")
		}
	}
	for _, v := range []*int64{in.UnitCost, in.SalePrice, in.BudgetMax, in.PlannedSpend} {
		if v != nil && (*v < 0 || *v > maxPurchaseCost) {
			return bad("假设金额必须为有效非负整数分")
		}
	}
	if in.Quantity > 0 {
		for _, v := range []*int64{in.UnitCost, in.SalePrice} {
			if v != nil {
				n, e := amount(*v, in.Quantity)
				if e != nil || n > maxPurchaseCost {
					return bad("假设投入或收入超出范围")
				}
			}
		}
	}
	return nil
}
func decisionHash(v types.DecisionProposal) string {
	raw, _ := json.Marshal(v)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func decisionMeta() types.Map {
	return types.Map{"money_unit": "cent", "currency": "CNY", "approval_scope": "exact_proposal_hash", "execution_mode": "owner_records_action_only", "causality": "observations_not_proof_of_recommendation_effect", "cost_basis": "fifo_v1_when_traceable_unknown_preserved"}
}
func decisionProductSnapshot(tx *repo.Repository, shop, product uint, sku *uint, start, end time.Time) (types.Map, error) {
	p, err := tx.GetProduct(shop, product, false, true)
	if err != nil {
		return nil, err
	}
	stock := p.Stock
	if sku != nil {
		v, e := tx.GetSKU(shop, product, *sku, false)
		if e != nil {
			return nil, e
		}
		stock = v.Stock
	}
	orders, err := tx.CompletedOrders(shop, types.TimeRange{Start: start, End: end}, true, 0)
	if err != nil {
		return nil, err
	}
	units, revenue := int64(0), int64(0)
	for _, o := range orders {
		for _, item := range o.Items {
			if item.ProductID != product || sku != nil && (item.SKUID == nil || *item.SKUID != *sku) {
				continue
			}
			units += int64(item.Quantity)
			v, e := amount(item.UnitPrice, item.Quantity)
			if e != nil {
				return nil, e
			}
			revenue, e = addAmount(revenue, v)
			if e != nil {
				return nil, e
			}
		}
	}
	profit, err := profitSnapshot(tx, shop, types.TimeRange{Start: start, End: end}, product, sku)
	if err != nil {
		return nil, err
	}
	return types.Map{"product_id": product, "sku_id": sku, "title": p.Title, "sales_units": units, "sales_amount": revenue, "net_sales_amount": profit.NetSalesAmount, "sales_cost": profit.SalesCost, "known_sales_cost": profit.KnownSalesCost, "unknown_cost_units": profit.UnknownCostUnits, "sales_gross_profit": profit.GrossProfit, "profit_status": profit.Status, "stock": stock, "stock_observed_at": time.Now(), "start_at": start, "end_at": end, "sales_basis": "completed_line_snapshots_before_refunds", "profit_basis": "attributable_revenue_minus_fifo_cost_after_recorded_refunds", "missing_fields": profit.MissingFields}, nil
}
func decisionProduct(tx *repo.Repository, d types.DecisionRecord) error {
	if decisionKind(d.DecisionProposal) == "restock" || d.SKUID != nil {
		return taskProduct(tx, d.ShopID, d.ProductID, d.SKUID)
	}
	_, err := tx.GetProduct(d.ShopID, d.ProductID, false, false)
	return err
}
func saveDecisionSnapshot(tx *repo.Repository, d *types.DecisionRecord) error {
	now := time.Now()
	if err := decisionProduct(tx, *d); err != nil {
		return err
	}
	baseline, err := decisionProductSnapshot(tx, d.ShopID, d.ProductID, d.SKUID, now.AddDate(0, 0, -d.EvaluationDays), now)
	if err != nil {
		return err
	}
	profile, err := tx.GetStoreProfile(d.ShopID)
	if err != nil {
		return err
	}
	evidence := types.Map{"product_baseline": baseline, "profile": profileView(profile), "generated_at": now, "assumption_basis": "proposal_prices_are_hypotheses_not_actual_sales_cost"}
	if d.OpportunityID != nil {
		o, e := tx.GetOpportunity(d.ShopID, *d.OpportunityID, false)
		if e != nil {
			return e
		}
		if o.ProductID != nil && *o.ProductID != d.ProductID {
			return bad("店内机会必须关联信号商品")
		}
		rows, total, e := tx.OpportunityEvidence(d.ShopID, o.ID)
		if e != nil {
			return e
		}
		evidence["opportunity"] = o
		evidence["opportunity_evidence"] = rows
		evidence["opportunity_evidence_total"] = total
	}
	raw, _ := json.Marshal(baseline)
	d.BaselineJSON = string(raw)
	raw, _ = json.Marshal(evidence)
	d.EvidenceJSON = string(raw)
	d.ParamsHash = decisionHash(d.DecisionProposal)
	return nil
}
func createDecision(tx *repo.Repository, shop uint, in types.DecisionProposal, source string, run *uint, call string) (types.DecisionRecord, error) {
	d := types.DecisionRecord{}
	if err := validateDecision(&in); err != nil {
		return d, err
	}
	if run != nil {
		old, e := tx.FindDecisionSource(*run, call)
		if e != nil {
			return d, e
		}
		if old != nil {
			return *old, nil
		}
	}
	d = types.DecisionRecord{ShopID: shop, DecisionProposal: in, Source: source, SourceRunID: run, SourceCallID: call, Status: "pending", Version: 1, ProposalVersion: 1}
	if err := saveDecisionSnapshot(tx, &d); err != nil {
		return d, err
	}
	if err := tx.CreateDecision(&d); err != nil {
		return d, err
	}
	raw, _ := json.Marshal(types.Map{"proposal": d.DecisionProposal, "params_hash": d.ParamsHash, "baseline": rawJSON(d.BaselineJSON), "evidence": rawJSON(d.EvidenceJSON)})
	err := tx.CreateDecisionRevision(&types.DecisionRevision{DecisionID: d.ID, ProposalVersion: 1, SnapshotJSON: string(raw)})
	return d, err
}
func (s *Service) CreateDecision(ctx context.Context, shop uint, in types.DecisionInput, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		d, e := createDecision(tx, shop, in.DecisionProposal, "owner", nil, "")
		return &d, e
	})
}
func decisionMissing(d types.DecisionRecord) []string {
	v := []string{}
	if decisionKind(d.DecisionProposal) != "restock" {
		if d.PlannedSpend == nil {
			v = append(v, "planned_spend")
		}
		if d.BudgetMax == nil {
			v = append(v, "budget_max")
		}
		return v
	}
	if d.Quantity < 1 {
		v = append(v, "quantity")
	}
	if d.UnitCost == nil {
		v = append(v, "unit_cost")
	}
	if d.SalePrice == nil {
		v = append(v, "sale_price")
	}
	if d.BudgetMax == nil {
		v = append(v, "budget_max")
	}
	return v
}
func decisionGate(tx *repo.Repository, d types.DecisionRecord) (types.BudgetGate, error) {
	if len(decisionMissing(d)) > 0 {
		return types.BudgetGate{Status: "unknown", Reason: "请补齐本次行动所需的金额与预算；采购方案另需数量、进价及售价"}, nil
	}
	if decisionKind(d.DecisionProposal) != "restock" {
		if *d.PlannedSpend > *d.BudgetMax {
			return types.BudgetGate{Status: "blocked", PlannedCost: *d.PlannedSpend, Reason: "预计支出超过本次预算"}, nil
		}
		if *d.PlannedSpend == 0 {
			zero := int64(0)
			return types.BudgetGate{Status: "ready", EffectiveCap: &zero, Reason: "已明确为零新增支出，仍由店主决定并登记执行"}, nil
		}
		return budgetGate(tx, types.BusinessTask{ShopID: d.ShopID, BudgetMax: *d.BudgetMax}, types.BusinessAction{Quantity: 1, UnitCost: *d.PlannedSpend})
	}
	return budgetGate(tx, types.BusinessTask{ShopID: d.ShopID, BudgetMax: *d.BudgetMax}, types.BusinessAction{Quantity: d.Quantity, UnitCost: *d.UnitCost})
}
func decisionView(tx *repo.Repository, d types.DecisionRecord) (types.DecisionView, error) {
	v := types.DecisionView{DecisionRecord: d, Baseline: rawJSON(d.BaselineJSON), Evidence: rawJSON(d.EvidenceJSON), ActualAction: rawJSON(d.ActualActionJSON), MissingFields: decisionMissing(d), Scenarios: []types.BusinessScenario{}, Feedback: []types.DecisionFeedbackView{}}
	var err error
	v.BudgetGate, err = decisionGate(tx, d)
	if err != nil {
		return v, err
	}
	if len(v.MissingFields) == 0 && decisionKind(d.DecisionProposal) == "restock" {
		v.Scenarios, err = simulationScenarios(types.BusinessAction{Quantity: d.Quantity, UnitCost: *d.UnitCost, SalePrice: *d.SalePrice, AssumedSellBPS: 6000})
		if err != nil {
			return v, err
		}
	}
	rows, err := tx.DecisionFeedback(d.ShopID, d.ID)
	if err != nil {
		return v, err
	}
	for _, f := range rows {
		v.Feedback = append(v.Feedback, types.DecisionFeedbackView{DecisionFeedback: f, ActualOutcome: rawJSON(f.ActualOutcomeJSON), Evaluation: rawJSON(f.EvaluationJSON)})
	}
	v.Revisions, err = tx.DecisionRevisions(d.ID)
	return v, err
}
func (s *Service) GetDecision(ctx context.Context, shop, id uint) (types.Response, error) {
	var v types.DecisionView
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		d, e := tx.GetDecision(shop, id, false)
		if e != nil {
			return e
		}
		v, e = decisionView(tx, d)
		return e
	})
	return types.Response{Data: v, Meta: decisionMeta()}, err
}
func (s *Service) ListDecisions(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "status", "product_id", "page", "page_size"); err != nil {
		return types.Response{}, err
	}
	status := q.Query("status")
	if status != "" && !validDecisionStatus(status) {
		return types.Response{}, bad("决策状态无效")
	}
	product := int64(0)
	var err error
	if q.Query("product_id") != "" {
		product, err = queryInt(q, "product_id", 0, 1, 1<<62)
		if err != nil {
			return types.Response{}, err
		}
	}
	opt, err := options(q, map[string]string{"id": "id"}, "id")
	if err != nil {
		return types.Response{}, err
	}
	rows, page, err := s.repo.WithContext(ctx).ListDecisions(shop, uint(product), status, opt)
	return types.Response{Data: rows, Pagination: &page, Meta: decisionMeta()}, err
}

func (s *Service) PatchDecision(ctx context.Context, shop, id uint, in types.DecisionPatch, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if err := tx.LockProfileShop(shop); err != nil {
			return nil, err
		}
		d, err := tx.GetDecision(shop, id, true)
		if err != nil {
			return nil, err
		}
		if d.Version != in.Version {
			return nil, conflict("DECISION_VERSION_CONFLICT", "决策已更新，请刷新")
		}
		if utf8.RuneCountInString(in.Note) > 1000 {
			return nil, bad("说明最多1000字")
		}
		if in.Proposal != nil {
			if d.Status != "pending" || (in.Status != "" && in.Status != "pending") {
				return nil, conflict("DECISION_IMMUTABLE", "只有待确认草稿能修正方案，已接受的方案不能改参数")
			}
			if d.ProposalVersion >= 20 {
				return nil, conflict("DECISION_REVISION_LIMIT", "草稿最多20版")
			}
			if err = validateDecision(in.Proposal); err != nil {
				return nil, err
			}
			d.DecisionProposal = *in.Proposal
			d.ProposalVersion++
			d.Version++
			if err = saveDecisionSnapshot(tx, &d); err != nil {
				return nil, err
			}
			if err = tx.SaveDecision(&d); err != nil {
				return nil, err
			}
			raw, _ := json.Marshal(types.Map{"proposal": d.DecisionProposal, "params_hash": d.ParamsHash, "baseline": rawJSON(d.BaselineJSON), "evidence": rawJSON(d.EvidenceJSON)})
			if err = tx.CreateDecisionRevision(&types.DecisionRevision{DecisionID: d.ID, ProposalVersion: d.ProposalVersion, SnapshotJSON: string(raw)}); err != nil {
				return nil, err
			}
			return &d, nil
		}
		now := time.Now()
		values := map[string]any{"version": d.Version + 1, "note": strings.TrimSpace(in.Note)}
		switch in.Status {
		case "accepted":
			if d.Status != "pending" {
				return nil, conflict("DECISION_NOT_PENDING", "只能接受待确认的方案")
			}
			if len(decisionMissing(d)) > 0 {
				return nil, conflict("DECISION_DATA_MISSING", "请先补齐数量、进价、售价及预算")
			}
			if in.ParamsHash != d.ParamsHash || decisionHash(d.DecisionProposal) != d.ParamsHash {
				return nil, conflict("DECISION_PARAMETERS_CHANGED", "确认的参数与当前草稿不一致")
			}
			if err = decisionProduct(tx, d); err != nil {
				return nil, err
			}
			gate, e := decisionGate(tx, d)
			if e != nil {
				return nil, e
			}
			if gate.Status != "ready" {
				return nil, conflict("BUDGET_NOT_READY", gate.Reason)
			}

			values["status"] = "accepted"
			values["accepted_at"] = now
			values["approved_params_hash"] = d.ParamsHash
		case "rejected":
			if d.Status != "pending" {
				return nil, conflict("DECISION_NOT_PENDING", "只能拒绝待确认草稿")
			}
			values["status"] = "rejected"
		case "canceled":
			if d.Status != "accepted" {
				return nil, conflict("DECISION_NOT_ACCEPTED", "只能取消已接受但未登记执行的方案")
			}
			values["status"] = "canceled"
		case "executed":
			if d.Status != "accepted" || in.ActualAction == nil {
				return nil, conflict("DECISION_ACTION_REQUIRED", "接受方案后才可登记实际行动")
			}
			if in.ParamsHash != d.ParamsHash || d.ApprovedParamsHash != d.ParamsHash {
				return nil, conflict("DECISION_PARAMETERS_CHANGED", "方案确认参数不一致")
			}
			a := in.ActualAction
			a.Description = strings.TrimSpace(a.Description)
			if a.Description == "" || utf8.RuneCountInString(a.Description) > 2000 || (decisionKind(d.DecisionProposal) == "restock" && (a.Quantity < 1 || a.UnitCost < 0)) {
				return nil, bad("请填写已完成行动、实际数量及非负进价")
			}
			var cost int64
			var e error
			if decisionKind(d.DecisionProposal) == "restock" {
				cost, e = amount(a.UnitCost, a.Quantity)
			} else {
				if a.Spend == nil || *a.Spend < 0 || a.Quantity != 0 || a.UnitCost != 0 || a.PurchaseID != nil {
					return nil, bad("请登记非采购行动的实际支出，零支出请明确填0，不可引用采购记录")
				}
				cost = *a.Spend
			}
			if e != nil || cost > maxPurchaseCost {
				return nil, bad("实际记录金额无效")
			}

			executed := now
			if a.ExecutedAt != nil {
				executed = *a.ExecutedAt
			}
			if executed.Before(d.CreatedAt) || executed.After(now) {
				return nil, bad("行动时间必须在建议创建后且不晚于当前时间")
			}
			source := "owner_recorded_unverified"
			if a.PurchaseID != nil {
				p, e := tx.GetPurchaseOrder(shop, *a.PurchaseID, false)
				if e != nil {
					return nil, e
				}
				if p.Status != types.PurchaseReceived || p.Receipt == nil {
					return nil, conflict("PURCHASE_NOT_RECEIVED", "引用采购需要已登记入库凭据")
				}
				matched := 0
				for _, item := range p.Items {
					sameSKU := (d.SKUID == nil && item.SKUID == nil) || (d.SKUID != nil && item.SKUID != nil && *d.SKUID == *item.SKUID)
					if item.ProductID == d.ProductID && sameSKU && item.UnitCost == a.UnitCost {
						matched += item.Quantity
					}
				}
				if matched != a.Quantity {
					return nil, bad("行动数量/进价与引用采购的本商品规格不一致")
				}
				source = "recorded_purchase_receipt"
			}
			gate, e := decisionGate(tx, d)
			if e != nil {
				return nil, e
			}
			cap := int64(0)
			budgetBreached := gate.EffectiveCap == nil
			if gate.EffectiveCap != nil {
				cap = *gate.EffectiveCap
				budgetBreached = cost > cap
			}
			raw, _ := json.Marshal(types.Map{"action_kind": decisionKind(d.DecisionProposal), "description": a.Description, "quantity": a.Quantity, "unit_cost": a.UnitCost, "cost": cost, "purchase_id": a.PurchaseID, "executed_at": executed, "source": source, "budget_breached_or_unknown": budgetBreached, "recording_only": true})
			baseline, e := decisionProductSnapshot(tx, shop, d.ProductID, d.SKUID, executed.AddDate(0, 0, -d.EvaluationDays), executed)
			if e != nil {
				return nil, e
			}
			baselineRaw, _ := json.Marshal(baseline)
			values["baseline_json"] = string(baselineRaw)
			due := executed.AddDate(0, 0, d.EvaluationDays)
			values["status"] = "executed"
			values["executed_at"] = executed
			values["evaluation_due_at"] = due
			values["actual_action_json"] = string(raw)
		default:
			return nil, bad("状态仅支持accepted/rejected/executed/canceled；草稿修正请传proposal")
		}
		if err = tx.UpdateDecision(&d, values); err != nil {
			return nil, err
		}
		return &d, nil
	})
}

func (s *Service) EvaluateDecision(ctx context.Context, shop, id uint, in types.DecisionEvaluationInput, m types.Mutation) (types.MutationResult, error) {
	return s.evaluateDecision(ctx, shop, id, in, m, "owner")
}
func (s *Service) evaluateDecision(ctx context.Context, shop, id uint, in types.DecisionEvaluationInput, m types.Mutation, source string) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		d, err := tx.GetDecision(shop, id, true)
		if err != nil {
			return nil, err
		}
		if d.Version != in.Version {
			return nil, conflict("DECISION_VERSION_CONFLICT", "决策已更新，请刷新")
		}
		if (d.Status != "executed" && d.Status != "evaluated") || d.ExecutedAt == nil || d.EvaluationDueAt == nil {
			return nil, conflict("DECISION_NOT_EXECUTED", "需要先登记实际行动")
		}
		if utf8.RuneCountInString(in.OwnerNotes) > 2000 {
			return nil, bad("评估备注最多2000字")
		}
		now := time.Now()
		end := now
		interim := now.Before(*d.EvaluationDueAt)
		if !interim {
			end = *d.EvaluationDueAt
		}
		actual, err := decisionProductSnapshot(tx, shop, d.ProductID, d.SKUID, *d.ExecutedAt, end)
		if err != nil {
			return nil, err
		}
		var baseline map[string]any
		if err = json.Unmarshal([]byte(d.BaselineJSON), &baseline); err != nil {
			return nil, bad("决策基线损坏")
		}
		baselineUnits, _ := baseline["sales_units"].(float64)
		units := actual["sales_units"].(int64)
		elapsed := end.Sub(*d.ExecutedAt).Hours() / 24
		var rateChange *float64
		if elapsed >= 1 && baselineUnits > 0 {
			value := (float64(units)/elapsed - baselineUnits/float64(d.EvaluationDays)) / (baselineUnits / float64(d.EvaluationDays))
			rateChange = &value
		}
		outcome := "insufficient_observation"
		if !interim {
			outcome = "target_not_reached"
			if units >= int64(d.ExpectedUnits) {
				outcome = "target_reached"
			}
		}
		evaluation := types.Map{"outcome": outcome, "expected_units": d.ExpectedUnits, "observed_units": units, "observed_days": elapsed, "daily_units_change": rateChange, "baseline_units": baselineUnits, "baseline_days": d.EvaluationDays, "causality": "只报告同期变化，没有对照组，不能断言建议导致变化", "uncertainty": []string{"未控制促销、价格、季节性或其他行动", "成本覆盖和退款归属以本次结果为准；毛利不包含经营费用和税费"}, "owner_notes": in.OwnerNotes}
		actualJSON, _ := json.Marshal(actual)
		evaluationJSON, _ := json.Marshal(evaluation)
		f := types.DecisionFeedback{Source: source, ShopID: shop, DecisionID: d.ID, ActualOutcomeJSON: string(actualJSON), EvaluationJSON: string(evaluationJSON), OwnerNotes: strings.TrimSpace(in.OwnerNotes), Interim: interim}
		if err = tx.CreateDecisionFeedback(&f); err != nil {
			return nil, err
		}
		status := d.Status
		if !interim {
			status = "evaluated"
		}
		if err = tx.UpdateDecision(&d, map[string]any{"status": status, "version": d.Version + 1, "last_feedback_id": f.ID}); err != nil {
			return nil, err
		}
		return &types.DecisionFeedbackView{DecisionFeedback: f, ActualOutcome: rawJSON(f.ActualOutcomeJSON), Evaluation: rawJSON(f.EvaluationJSON)}, nil
	})
}

// Only already recorded actions are reviewed. Optimistic version checks and the
// existing row lock ensure concurrent workers cannot create duplicate final reviews.
func (s *Service) ProcessDueDecisionReviews(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 20 {
		limit = 10
	}
	rows, err := s.repo.WithContext(ctx).DueDecisionReviews(time.Now(), limit)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, d := range rows {
		if ctx.Err() != nil {
			return count, ctx.Err()
		}
		_, e := s.evaluateDecision(ctx, d.ShopID, d.ID, types.DecisionEvaluationInput{Version: d.Version}, types.Mutation{Status: 200}, "scheduled")
		if e == nil {
			count++
		}
	}
	return count, nil
}
func (s *Service) GetDecisionFeedback(ctx context.Context, shop, decision, id uint) (types.Response, error) {
	v, err := s.repo.WithContext(ctx).GetDecisionFeedback(shop, id)
	if err != nil {
		return types.Response{}, err
	}
	if v.DecisionID != decision {
		return types.Response{}, types.Missing()
	}
	return types.Response{Data: types.DecisionFeedbackView{DecisionFeedback: v, ActualOutcome: rawJSON(v.ActualOutcomeJSON), Evaluation: rawJSON(v.EvaluationJSON)}, Meta: decisionMeta()}, nil
}
func (s *Service) GetDecisionRevision(ctx context.Context, shop, decision, id uint) (types.Response, error) {
	tx := s.repo.WithContext(ctx)
	if _, err := tx.GetDecision(shop, decision, false); err != nil {
		return types.Response{}, err
	}
	rows, err := tx.DecisionRevisions(decision)
	if err != nil {
		return types.Response{}, err
	}
	for _, r := range rows {
		if r.ID == id {
			return response(types.Map{"id": r.ID, "proposal_version": r.ProposalVersion, "snapshot": rawJSON(r.SnapshotJSON), "created_at": r.CreatedAt}, nil)
		}
	}
	return types.Response{}, types.Missing()
}
