package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

func preparedScenarios(a types.BusinessAction) ([]types.BusinessScenario, error) {
	rows := []types.BusinessScenario{}
	for _, band := range []struct {
		name string
		bps  int
	}{
		{"保守", max(0, a.AssumedSellBPS-3000)}, {"基准", a.AssumedSellBPS}, {"乐观", min(10000, a.AssumedSellBPS+3000)},
	} {
		copy := a
		copy.AssumedSellBPS = band.bps
		v, err := simulationScenarios(copy)
		if err != nil {
			return nil, err
		}
		row := v[1]
		row.Name = fmt.Sprintf("%s · %g%%", band.name, float64(band.bps)/100)
		rows = append(rows, row)
	}
	return rows, nil
}

func simulationProposal(tx *repo.Repository, shop, id uint, a types.SimulationAdjustment) (types.SimulationProposal, error) {
	p := types.SimulationProposal{Sources: map[string]string{}, MissingFields: []string{}, Risks: []string{}, ValidationRules: []string{}, Scenarios: []types.BusinessScenario{}, SKUs: []types.SimulationSKU{}}
	o, err := opportunityDetail(tx, shop, id)
	if err != nil {
		return p, err
	}
	profile := o.StoreProfile
	interval := 60
	p.Params = types.BusinessTaskInput{Title: "机会验证", Objective: "观察真实成交与库存，核对机会是否值得继续跟进。", ObservationDays: 7, TargetUnits: 1, AssumedSellBPS: 6000, CheckEveryMinutes: &interval}
	p.Sources["title"] = "按机会及关联商品生成"
	p.Sources["observation_days"] = "建议观察7天，可调整；后台每小时记录一次"
	p.Sources["assumed_sell_bps"] = "情景模板60%，上下各30个百分点；不是销量预测"
	productID := a.ProductID
	if o.ProductID != nil {
		if productID != 0 && productID != *o.ProductID {
			return p, bad("店内机会必须使用信号商品")
		}
		productID = *o.ProductID
	} else if productID == 0 && len(o.Dossier.Products) > 0 {
		productID = o.Dossier.Products[0].ProductID
	}
	p.Params.ProductID = productID
	if productID == 0 {
		p.MissingFields = append(p.MissingFields, "product_id")
		p.Summary = "尚无已确认的关联商品，请先选择本店商品。"
		return p, nil
	}
	product, err := tx.GetProduct(shop, productID, false, true)
	if err != nil {
		return p, err
	}
	p.ProductTitle = product.Title
	p.Params.Title = fmt.Sprintf("%s · 机会验证", product.Title)
	p.Sources["product_id"] = "继承机会的关联商品"
	if a.ProductID != 0 {
		p.Sources["product_id"] = "店主选定的本店商品"
	}
	if len([]rune(p.Params.Title)) > 200 {
		p.Params.Title = string([]rune(p.Params.Title)[:200])
	}
	now := time.Now()
	w := metricWindow(7, now)
	orders, err := tx.CompletedOrders(shop, types.TimeRange{Start: w.PreviousStart, End: w.End}, true, 0)
	if err != nil {
		return p, err
	}
	current, previous := map[uint]int64{}, map[uint]int64{}
	for _, order := range orders {
		for _, item := range order.Items {
			if item.ProductID != productID {
				continue
			}
			key := uint(0)
			if item.SKUID != nil {
				key = *item.SKUID
			}
			if !order.CompletedAt.Before(w.Start) {
				current[key] += int64(item.Quantity)
			} else {
				previous[key] += int64(item.Quantity)
			}
		}
	}
	skus, err := tx.ListSKUs(shop, productID)
	if err != nil {
		return p, err
	}
	for _, sku := range skus {
		p.SKUs = append(p.SKUs, types.SimulationSKU{ID: sku.ID, Label: sku.Color + " / " + sku.Size, Stock: sku.Stock, SalesUnits: current[sku.ID]})
	}
	sort.Slice(p.SKUs, func(i, j int) bool {
		if p.SKUs[i].SalesUnits != p.SKUs[j].SalesUnits {
			return p.SKUs[i].SalesUnits > p.SKUs[j].SalesUnits
		}
		return p.SKUs[i].ID < p.SKUs[j].ID
	})
	p.Params.SKUID = a.SKUID
	if product.HasVariants && a.SKUID == nil && len(p.SKUs) > 0 && p.SKUs[0].SalesUnits > 0 {
		chosen := p.SKUs[0].ID
		p.Params.SKUID = &chosen
		p.Sources["sku_id"] = "近7天有规格记录的成交中，件数最多的规格；并列按编号"
	} else if a.SKUID != nil {
		p.Sources["sku_id"] = "店主指定规格"
	}
	p.Stock = product.Stock
	if p.Params.SKUID != nil {
		if err = taskProduct(tx, shop, productID, p.Params.SKUID); err != nil {
			return p, err
		}
		for _, sku := range p.SKUs {
			if sku.ID == *p.Params.SKUID {
				p.Stock = sku.Stock
			}
		}
		p.CurrentUnits, p.PreviousUnits = current[*p.Params.SKUID], previous[*p.Params.SKUID]
	} else {
		for _, n := range current {
			p.CurrentUnits += n
		}
		for _, n := range previous {
			p.PreviousUnits += n
		}
	}
	if product.HasVariants {
		p.UnassignedSKUUnits = current[0]
		if current[0] > 0 {
			p.Risks = append(p.Risks, "有成交未记录规格，不能据此认定某个规格最畅销。")
		}
	}
	p.PendingUnits, err = tx.PendingProductUnits(shop, productID, p.Params.SKUID)
	if err != nil {
		return p, err
	}
	if a.ObservationDays != nil {
		p.Params.ObservationDays = *a.ObservationDays
		p.Sources["observation_days"] = "店主调整的观察期"
	}
	if p.Params.ObservationDays < 1 || p.Params.ObservationDays > 90 {
		return p, bad("观察期支持1至90天")
	}
	p.Params.TargetUnits = max(1, int((p.CurrentUnits*int64(p.Params.ObservationDays)+6)/7))
	p.Sources["target_units"] = "按近7天同规格成交折算观察期目标；未扣退款，不代表未来需求"
	if p.CurrentUnits == 0 {
		p.Sources["target_units"] = "暂无近期成交，先以1件作为最小验证目标；不是预测"
	}
	if a.TargetUnits != nil {
		p.Params.TargetUnits = *a.TargetUnits
		p.Sources["target_units"] = "店主调整的验证目标"
	}
	if p.Params.TargetUnits < 1 || p.Params.TargetUnits > 100000000 {
		return p, bad("目标成交件数无效")
	}
	deficit := max(int64(0), int64(p.Params.TargetUnits)-int64(p.Stock)-p.PendingUnits)
	p.Strategy = "purchase_simulation"
	if deficit == 0 || p.CurrentUnits == 0 || o.Recommendation == "do_not_follow" || !o.SignalActive {
		p.Strategy = "observe_existing"
	}
	if a.Strategy != "" {
		p.Strategy = a.Strategy
	}
	if p.Strategy != "purchase_simulation" && p.Strategy != "observe_existing" {
		return p, bad("验证方式无效")
	}
	p.Params.Quantity = int(deficit)
	p.Sources["quantity"] = "观察期目标减当前同规格现货及已登记待到货数量"
	p.Params.BudgetMax = profile.EffectiveTrialCap
	p.Sources["budget_max"] = "店主已声明现金减最低保留额，并受单次试错上限约束"
	price := product.Price
	p.Params.SalePrice = &price
	p.Sources["sale_price"] = "当前商品标价，作为情景售价假设"
	if !product.HasVariants || p.Params.SKUID != nil {
		cost, e := inventoryCostSnapshot(tx, shop, productID, p.Params.SKUID)
		if e != nil {
			return p, e
		}
		if len(cost.Units) == 1 {
			p.Params.UnitCost = cost.Units[0].LatestReceivedUnitCost
		}
	}
	p.Sources["unit_cost"] = "最近已收货采购单价，仅作历史参考，待核对当前报价"
	if a.Quantity == nil && p.Params.UnitCost != nil && *p.Params.UnitCost > 0 && p.Params.BudgetMax != nil {
		cap := int(*p.Params.BudgetMax / *p.Params.UnitCost)
		if p.Params.Quantity > cap {
			p.Params.Quantity = cap
			p.Sources["quantity"] += "，再按店铺试错上限限制批量"
		}
	}
	if a.Quantity != nil {
		p.Params.Quantity = *a.Quantity
		p.Sources["quantity"] = "店主调整的假设采购数量"
	}
	if a.UnitCost != nil {
		p.Params.UnitCost = a.UnitCost
		p.Sources["unit_cost"] = "店主补充的情景进价假设"
	}
	if a.SalePrice != nil {
		p.Params.SalePrice = a.SalePrice
		p.Sources["sale_price"] = "店主调整的情景售价假设"
	}
	if a.BudgetMax != nil {
		p.Params.BudgetMax = a.BudgetMax
		p.Sources["budget_max"] = "店主调整的任务上限，仍受店铺资金约束限制"
	}
	if a.AssumedSellBPS != nil {
		p.Params.AssumedSellBPS = *a.AssumedSellBPS
		p.Sources["assumed_sell_bps"] = "店主调整的基准假设，上下各30个百分点"
	}
	if p.Params.Quantity < 0 || p.Params.Quantity > 100000000 || p.Params.AssumedSellBPS < 0 || p.Params.AssumedSellBPS > 10000 {
		return p, bad("采购数量或售罄率假设无效")
	}
	for _, value := range []*int64{p.Params.UnitCost, p.Params.SalePrice, p.Params.BudgetMax} {
		if value != nil && (*value < 0 || *value > maxPurchaseCost) {
			return p, bad("金额假设必须是有效非负整数分")
		}
	}
	p.ValidationRules = []string{fmt.Sprintf("观察%d天，核对新增真实成交是否达到%d件；达标后重新评估投入，未达标停止追加并分析原因。", p.Params.ObservationDays, p.Params.TargetUnits), "现货、资金约束或机会依据发生变化时，停止沿用旧方案并重新评估。", "同期成交只作为经营观测，不能证明该方案带来销量提升。"}
	p.References = types.SimulationReferences{UnitCost: p.Params.UnitCost, SalePrice: p.Params.SalePrice, BudgetMax: p.Params.BudgetMax}
	if p.Strategy == "observe_existing" {
		zero := int64(0)
		p.Params.Quantity = 0
		p.Params.UnitCost = nil
		p.Params.SalePrice = nil
		p.Params.BudgetMax = &zero
		p.BudgetGate = types.BudgetGate{Status: "ready", EffectiveCap: &zero, Reason: "只观察现有经营数据，新增投入为0", ProfileVersion: profile.Version}
		p.Summary = "建议先观察现货与真实成交，暂不增加采购投入。"
		p.Sources["quantity"] = "当前库存、近期成交及机会状态支持先观察；新增采购0件"
		p.Sources["budget_max"] = "零新增投入的观察方案"
	} else {
		p.Summary = "建议先比较小批量采购情景，确认假设后启动验证。"
		if product.HasVariants && p.Params.SKUID == nil {
			p.MissingFields = append(p.MissingFields, "sku_id")
		}
		if p.Params.Quantity < 1 {
			p.MissingFields = append(p.MissingFields, "quantity")
		}
		if p.Params.UnitCost == nil {
			p.MissingFields = append(p.MissingFields, "unit_cost")
		}
		if p.Params.SalePrice == nil {
			p.MissingFields = append(p.MissingFields, "sale_price")
		}
		if p.Params.BudgetMax == nil {
			p.MissingFields = append(p.MissingFields, "store_budget")
		}
		if p.Params.UnitCost != nil && p.Params.SalePrice != nil && p.Params.Quantity > 0 {
			action := types.BusinessAction{UnitCost: *p.Params.UnitCost, SalePrice: *p.Params.SalePrice, Quantity: p.Params.Quantity, AssumedSellBPS: p.Params.AssumedSellBPS}
			for _, price := range []int64{action.UnitCost, action.SalePrice} {
				n, e := amount(price, action.Quantity)
				if e != nil || n > maxPurchaseCost {
					return p, bad("情景金额超出有效范围")
				}
			}
			p.Scenarios, err = preparedScenarios(action)
			if err != nil {
				return p, err
			}
			budget := int64(0)
			if p.Params.BudgetMax != nil {
				budget = *p.Params.BudgetMax
			}
			p.BudgetGate, err = budgetGate(tx, types.BusinessTask{ShopID: shop, BudgetMax: budget}, action)
			if err != nil {
				return p, err
			}
			if p.BudgetGate.Status != "ready" {
				p.MissingFields = append(p.MissingFields, "budget_gate")
			}
		} else {
			p.BudgetGate = types.BudgetGate{Status: "unknown", Reason: "补齐关键假设后计算资金约束", ProfileVersion: profile.Version}
		}
		p.Risks = append(p.Risks, "进价仅为情景假设，历史收货价只供参考；收益未计运营费用、税费及退款。", "三档售罄率仅作敏感性假设，不能作为实际售罄概率。")
		if deficit == 0 {
			p.Risks = append(p.Risks, "现货及登记待到货已覆盖目标，新增采购并非当前缺口。")
		}
	}
	active, err := tx.ActiveOpportunityValidation(shop, id)
	if err != nil {
		return p, err
	}
	if active {
		p.MissingFields = append(p.MissingFields, "active_validation")
	}
	if o.Status == "archived" {
		p.MissingFields = append(p.MissingFields, "archived")
	}
	p.CanStart = len(p.MissingFields) == 0
	// No wall clock in the hash: approval binds reviewed business data, not render time.
	raw, _ := json.Marshal(struct {
		Proposal           types.SimulationProposal
		OpportunityVersion uint
		ProfileVersion     int64
	}{p, o.Version, profile.Version})
	sum := sha256.Sum256(raw)
	p.Hash = hex.EncodeToString(sum[:])
	return p, nil
}

func (s *Service) PreviewOpportunitySimulation(ctx context.Context, shop, id uint, a types.SimulationAdjustment) (types.Response, error) {
	var p types.SimulationProposal
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error { var e error; p, e = simulationProposal(tx, shop, id, a); return e })
	return types.Response{Data: p, Meta: types.Map{"preparation": "business_data_and_explicit_assumptions", "money_unit": "cent", "execution": "simulation_or_observation_only"}}, err
}

func (s *Service) StartOpportunitySimulation(ctx context.Context, shop, id uint, in types.SimulationStart, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if err := tx.LockProfileShop(shop); err != nil {
			return nil, err
		}
		o, err := tx.GetOpportunity(shop, id, true)
		if err != nil {
			return nil, err
		}
		p, err := simulationProposal(tx, shop, id, in.Adjustments)
		if err != nil {
			return nil, err
		}
		if p.Params.ProductID > 0 {
			if _, err = tx.GetProduct(shop, p.Params.ProductID, true, false); err != nil {
				return nil, err
			}
			p, err = simulationProposal(tx, shop, id, in.Adjustments)
			if err != nil {
				return nil, err
			}
		}
		if in.ProposalHash == "" || in.ProposalHash != p.Hash {
			return nil, conflict("PROPOSAL_CHANGED", "方案或经营数据已变化，请重新预览后确认")
		}
		if !p.CanStart {
			return nil, conflict("PROPOSAL_INCOMPLETE", "请补齐关键依据，或打开已有验证任务")
		}
		result := types.SimulationStarted{Status: "observing"}
		if p.Strategy == "observe_existing" {
			zero := int64(0)
			d, err := createDecision(tx, shop, types.DecisionProposal{ActionKind: "observe", ProductID: p.Params.ProductID, SKUID: p.Params.SKUID, OpportunityID: &id, Problem: p.Params.Title, Recommendation: p.Summary, Hypothesis: "以实际成交核对机会是否持续，现阶段无需新增采购。", Steps: []string{"记录观察起点的库存和成交基线", "在观察期结束后自动复盘同期实际成交与现货"}, StopConditions: p.ValidationRules, Risks: p.Risks, ExpectedUnits: p.Params.TargetUnits, EvaluationDays: p.Params.ObservationDays, PlannedSpend: &zero, BudgetMax: &zero}, "prepared_observation", nil, "")
			if err != nil {
				return nil, err
			}
			now := time.Now()
			due := now.AddDate(0, 0, d.EvaluationDays)
			raw, _ := json.Marshal(types.Map{"action_kind": "observe", "description": "店主确认启动系统观察，无采购或推广执行记录。", "quantity": 0, "unit_cost": 0, "cost": 0, "executed_at": now, "source": "system_observation_started", "recording_only": true, "budget_breached_or_unknown": false, "reviewed_proposal_hash": p.Hash})
			err = tx.UpdateDecision(&d, map[string]any{"status": "executed", "version": d.Version + 1, "approved_params_hash": d.ParamsHash, "accepted_at": now, "executed_at": now, "evaluation_due_at": due, "actual_action_json": string(raw)})
			if err != nil {
				return nil, err
			}
			result.ID = d.ID
			result.Kind = "decision"
		} else {
			task, err := createBusinessTask(tx, shop, p.Params, "opportunity", id)
			if err != nil {
				return nil, err
			}
			action, err := tx.GetBusinessAction(shop, task.ActiveActionID)
			if err != nil {
				return nil, err
			}
			gate, err := requireBudget(tx, task, action)
			if err != nil {
				return nil, err
			}
			now := time.Now()
			approval := types.BusinessApproval{ShopID: shop, TaskID: task.ID, ActionID: action.ID, ParamsHash: action.ParamsHash, ProfileVersion: gate.ProfileVersion, ApprovedAt: now, ExpiresAt: now.Add(24 * time.Hour)}
			if err = tx.CreateBusinessApproval(&approval); err != nil {
				return nil, err
			}
			execution := types.BusinessExecution{ShopID: shop, TaskID: task.ID, ActionID: action.ID, ApprovalID: approval.ID, Mode: "simulation", ParamsHash: action.ParamsHash}
			if err = tx.CreateBusinessExecution(&execution); err != nil {
				return nil, err
			}
			for _, row := range p.Scenarios {
				row.ExecutionID = execution.ID
				if err = tx.CreateBusinessScenario(&row); err != nil {
					return nil, err
				}
			}
			if err = tx.UpdateBusinessAction(&action, "executed"); err != nil {
				return nil, err
			}
			next := now.Add(time.Hour)
			deadline := now.AddDate(0, 0, task.ObservationDays)
			if err = tx.UpdateBusinessTask(&task, map[string]any{"status": "observing", "version": task.Version + 1, "next_run_at": next, "deadline": deadline}); err != nil {
				return nil, err
			}
			result.ID = task.ID
			result.Kind = "task"
		}
		if err = tx.UpdateOpportunity(&o, map[string]any{"status": "validating", "version": o.Version + 1}); err != nil {
			return nil, err
		}
		return &result, nil
	})
}
