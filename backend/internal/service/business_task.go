package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

func taskMeta() types.Map {
	return types.Map{"mode": "simulation_only", "money_unit": "cent", "currency": "CNY", "observation_basis": "completed_sales_since_simulation_before_refunds", "causality": "observations_do_not_prove_simulation_effect", "observation_detail_limit": 20}
}
func validTaskStatus(status string) bool {
	switch status {
	case "waiting_approval", "ready_to_simulate", "observing", "paused", "needs_replan", "completed", "canceled", "failed":
		return true
	}
	return false
}
func validateTaskInput(in *types.BusinessTaskInput) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Objective = strings.TrimSpace(in.Objective)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 200 || utf8.RuneCountInString(in.Objective) > 2000 || in.ProductID == 0 || in.TargetUnits < 1 || in.TargetUnits > 100000000 || in.ObservationDays < 1 || in.ObservationDays > 90 {
		return bad("任务名称、商品、成交件数目标及1至90天观察期必填")
	}
	if in.Quantity < 1 || in.Quantity > 100000000 || in.UnitCost == nil || *in.UnitCost < 0 || in.SalePrice == nil || *in.SalePrice < 0 || in.BudgetMax == nil || *in.BudgetMax < 0 || *in.BudgetMax > maxPurchaseCost || in.AssumedSellBPS < 0 || in.AssumedSellBPS > 10000 {
		return bad("数量、非负假设进价/售价、任务预算和0至10000的假设售罄率必填")
	}
	if in.SKUID != nil && *in.SKUID == 0 {
		return bad("sku_id必须是正整数")
	}
	for _, price := range []int64{*in.UnitCost, *in.SalePrice} {
		value, err := amount(price, in.Quantity)
		if err != nil || value > maxPurchaseCost {
			return bad("模拟投入或最大情景收入超出有效范围")
		}
	}
	if in.CheckEveryMinutes == nil {
		n := 60
		in.CheckEveryMinutes = &n
	}
	if *in.CheckEveryMinutes < 1 || *in.CheckEveryMinutes > 1440 {
		return bad("检查间隔支持1至1440分钟")
	}
	return nil
}
func taskProduct(tx *repo.Repository, shop, product uint, skuID *uint) error {
	p, err := tx.GetProduct(shop, product, false, false)
	if err != nil {
		return err
	}
	if p.HasVariants != (skuID != nil) {
		return bad("多规格任务必须选择本款SKU，未分规格商品不能选择SKU")
	}
	if skuID != nil {
		_, err = tx.GetSKU(shop, product, *skuID, false)
	}
	return err
}
func actionHash(a types.BusinessAction) string {
	params := struct {
		Task        uint
		Plan        int
		Product     uint
		SKU         *uint
		Quantity    int
		Cost, Price int64
		SellBPS     int
	}{a.TaskID, a.PlanVersion, a.ProductID, a.SKUID, a.Quantity, a.UnitCost, a.SalePrice, a.AssumedSellBPS}
	raw, _ := json.Marshal(params)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func addBusinessPlan(tx *repo.Repository, task *types.BusinessTask, in types.BusinessTaskInput) error {
	plan := types.BusinessPlan{TaskID: task.ID, Version: task.PlanVersion, Objective: in.Objective, Steps: "核对商品与资金约束 → 人工审批假设参数 → 运行采购情景模拟 → 观察同期真实成交和现货 → 达标结束或重新规划"}
	if err := tx.CreateBusinessPlan(&plan); err != nil {
		return err
	}
	action := types.BusinessAction{ShopID: task.ShopID, TaskID: task.ID, PlanVersion: task.PlanVersion, Kind: "simulate_purchase", ProductID: in.ProductID, SKUID: in.SKUID, Quantity: in.Quantity, UnitCost: *in.UnitCost, SalePrice: *in.SalePrice, AssumedSellBPS: in.AssumedSellBPS, Status: "draft"}
	action.ParamsHash = actionHash(action)
	if err := tx.CreateBusinessAction(&action); err != nil {
		return err
	}
	task.ActiveActionID = action.ID
	return tx.UpdateBusinessTask(task, map[string]any{"active_action_id": action.ID})
}
func createBusinessTask(tx *repo.Repository, shop uint, in types.BusinessTaskInput, source string, sourceID uint) (types.BusinessTask, error) {
	if err := validateTaskInput(&in); err != nil {
		return types.BusinessTask{}, err
	}
	if err := taskProduct(tx, shop, in.ProductID, in.SKUID); err != nil {
		return types.BusinessTask{}, err
	}
	task := types.BusinessTask{ShopID: shop, ProductID: in.ProductID, SKUID: in.SKUID, Title: in.Title, Objective: in.Objective, SourceKind: source, SourceID: sourceID, TargetUnits: in.TargetUnits, BudgetMax: *in.BudgetMax, ObservationDays: in.ObservationDays, CheckEveryMinutes: *in.CheckEveryMinutes, Status: "waiting_approval", PlanVersion: 1, Version: 1}
	if err := tx.CreateBusinessTask(&task); err != nil {
		return task, err
	}
	err := addBusinessPlan(tx, &task, in)
	return task, err
}
func (s *Service) CreateBusinessTask(ctx context.Context, shop uint, in types.BusinessTaskInput, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		task, err := createBusinessTask(tx, shop, in, "manual", 0)
		return &task, err
	})
}
func (s *Service) ListBusinessTasks(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "status", "page", "page_size"); err != nil {
		return types.Response{}, err
	}
	status := q.Query("status")
	if status != "" && !validTaskStatus(status) {
		return types.Response{}, bad("任务状态无效")
	}
	opt, err := options(q, map[string]string{"id": "id", "created_at": "created_at"}, "id")
	if err != nil {
		return types.Response{}, err
	}
	rows, page, err := s.repo.WithContext(ctx).ListBusinessTasks(shop, status, opt)
	return types.Response{Data: rows, Pagination: &page, Meta: taskMeta()}, err
}
func budgetGate(tx *repo.Repository, task types.BusinessTask, action types.BusinessAction) (types.BudgetGate, error) {
	cost, err := amount(action.UnitCost, action.Quantity)
	if err != nil {
		return types.BudgetGate{}, err
	}
	profile, err := tx.GetStoreProfile(task.ShopID)
	if err != nil {
		return types.BudgetGate{}, err
	}
	view := profileView(profile)
	gate := types.BudgetGate{PlannedCost: cost, ProfileVersion: profile.Version, Status: "unknown", Reason: "请先在店铺画像填写可用现金、最低保留额和单次试错预算"}
	if view.EffectiveTrialCap == nil {
		return gate, nil
	}
	cap := min(task.BudgetMax, *view.EffectiveTrialCap)
	gate.EffectiveCap = &cap
	gate.Status = "ready"
	gate.Reason = "符合当前任务预算及店主声明的资金约束"
	if cost > cap {
		gate.Status = "exceeds"
		gate.Reason = "模拟投入超过当前任务或店铺试错上限"
	}
	return gate, nil
}
func requireBudget(tx *repo.Repository, task types.BusinessTask, action types.BusinessAction) (types.BudgetGate, error) {
	gate, err := budgetGate(tx, task, action)
	if err != nil {
		return gate, err
	}
	if gate.Status == "unknown" {
		return gate, conflict("BUDGET_UNKNOWN", gate.Reason)
	}
	if gate.Status != "ready" {
		return gate, conflict("BUDGET_EXCEEDED", gate.Reason)
	}
	return gate, nil
}
func (s *Service) GetBusinessTask(ctx context.Context, shop, id uint) (types.Response, error) {
	var result types.BusinessTaskDetail
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		var err error
		result, err = tx.BusinessTaskDetail(shop, id)
		if err != nil {
			return err
		}
		action, err := tx.GetBusinessAction(shop, result.ActiveActionID)
		if err != nil {
			return err
		}
		result.BudgetGate, err = budgetGate(tx, result.BusinessTask, action)
		return err
	})
	return types.Response{Data: result, Meta: taskMeta()}, err
}
func (s *Service) ReplanBusinessTask(ctx context.Context, shop, id uint, in types.BusinessTaskReplan, m types.Mutation) (types.MutationResult, error) {
	if err := validateTaskInput(&in.BusinessTaskInput); err != nil {
		return types.MutationResult{}, err
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		task, err := tx.GetBusinessTask(shop, id, true)
		if err != nil {
			return nil, err
		}
		if task.Version != in.Version {
			return nil, conflict("TASK_VERSION_CONFLICT", "任务已更新，请重新载入")
		}
		if task.Status == "completed" || task.Status == "canceled" || task.PlanVersion >= 20 {
			return nil, conflict("TASK_NOT_REPLANNABLE", "已结束任务或超过20版计划不能重新规划")
		}
		if err = taskProduct(tx, shop, in.ProductID, in.SKUID); err != nil {
			return nil, err
		}
		old, err := tx.GetBusinessAction(shop, task.ActiveActionID)
		if err != nil {
			return nil, err
		}
		if old.Status != "executed" {
			if err = tx.UpdateBusinessAction(&old, "superseded"); err != nil {
				return nil, err
			}
		}
		values := map[string]any{"title": in.Title, "objective": in.Objective, "product_id": in.ProductID, "sku_id": in.SKUID, "target_units": in.TargetUnits, "budget_max": *in.BudgetMax, "observation_days": in.ObservationDays, "check_every_minutes": *in.CheckEveryMinutes, "plan_version": task.PlanVersion + 1, "version": task.Version + 1, "status": "waiting_approval", "next_run_at": nil, "deadline": nil, "lease_token": "", "lease_until": nil, "retry_count": 0, "last_error": ""}
		if err = tx.UpdateBusinessTask(&task, values); err != nil {
			return nil, err
		}
		task, err = tx.GetBusinessTask(shop, id, false)
		if err != nil {
			return nil, err
		}
		if err = addBusinessPlan(tx, &task, in.BusinessTaskInput); err != nil {
			return nil, err
		}
		return &task, nil
	})
}
func activeBusinessAction(tx *repo.Repository, shop, id uint) (types.BusinessTask, types.BusinessAction, error) {
	action, err := tx.GetBusinessAction(shop, id)
	if err != nil {
		return types.BusinessTask{}, action, err
	}
	task, err := tx.GetBusinessTask(shop, action.TaskID, true)
	if err != nil {
		return task, action, err
	}
	action, err = tx.GetBusinessAction(shop, id)
	if err != nil {
		return task, action, err
	}
	if task.ActiveActionID != action.ID || task.PlanVersion != action.PlanVersion {
		return task, action, conflict("ACTION_SUPERSEDED", "该方案已被新计划替代")
	}
	return task, action, nil
}
func confirmAction(task types.BusinessTask, action types.BusinessAction, in types.BusinessActionConfirm) error {
	if in.TaskVersion != task.Version {
		return conflict("TASK_VERSION_CONFLICT", "任务版本已变化，请重新载入")
	}
	if in.ParamsHash == "" || in.ParamsHash != action.ParamsHash || actionHash(action) != action.ParamsHash {
		return conflict("ACTION_PARAMETERS_CHANGED", "方案参数与确认版本不一致")
	}
	return nil
}
func (s *Service) ApproveBusinessAction(ctx context.Context, shop, id uint, in types.BusinessActionConfirm, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if err := tx.LockProfileShop(shop); err != nil {
			return nil, err
		}
		task, action, err := activeBusinessAction(tx, shop, id)
		if err != nil {
			return nil, err
		}
		if err = confirmAction(task, action, in); err != nil {
			return nil, err
		}
		if task.Status != "waiting_approval" || action.Status != "draft" {
			return nil, conflict("ACTION_NOT_APPROVABLE", "当前方案不在待审批状态")
		}
		if err = taskProduct(tx, shop, action.ProductID, action.SKUID); err != nil {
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
		if err = tx.UpdateBusinessAction(&action, "approved"); err != nil {
			return nil, err
		}
		if err = tx.UpdateBusinessTask(&task, map[string]any{"status": "ready_to_simulate", "version": task.Version + 1}); err != nil {
			return nil, err
		}
		return &approval, nil
	})
}
func simulationScenarios(action types.BusinessAction) ([]types.BusinessScenario, error) {
	cost, err := amount(action.UnitCost, action.Quantity)
	if err != nil {
		return nil, err
	}
	var breakEven *int64
	if action.SalePrice > 0 {
		n := (cost + action.SalePrice - 1) / action.SalePrice
		breakEven = &n
	}
	rows := []types.BusinessScenario{}
	for _, entry := range []struct {
		name string
		bps  int
	}{{"未售出", 0}, {"店主假设", action.AssumedSellBPS}, {"全部售出", 10000}} {
		sold := int(int64(action.Quantity) * int64(entry.bps) / 10000)
		revenue := int64(sold) * action.SalePrice
		soldCost := int64(sold) * action.UnitCost
		rows = append(rows, types.BusinessScenario{Name: entry.name, SoldQuantity: sold, PurchaseCost: cost, Revenue: revenue, AssumedSoldGrossProfit: revenue - soldCost, NetCashRecovery: revenue - cost, RemainingCost: cost - soldCost, BreakEvenUnits: breakEven})
	}
	return rows, nil
}
func (s *Service) ExecuteBusinessAction(ctx context.Context, shop, id uint, in types.BusinessActionConfirm, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if err := tx.LockProfileShop(shop); err != nil {
			return nil, err
		}
		task, action, err := activeBusinessAction(tx, shop, id)
		if err != nil {
			return nil, err
		}
		if err = confirmAction(task, action, in); err != nil {
			return nil, err
		}
		if task.Status != "ready_to_simulate" || action.Status != "approved" || action.Kind != "simulate_purchase" {
			return nil, conflict("ACTION_NOT_EXECUTABLE", "方案必须先审批且只能运行模拟")
		}
		approval, err := tx.GetBusinessApproval(action.ID)
		if err != nil {
			return nil, err
		}
		if approval.ParamsHash != action.ParamsHash || !time.Now().Before(approval.ExpiresAt) {
			return nil, conflict("APPROVAL_EXPIRED", "审批已过期或参数变化，请重新规划并审批")
		}
		if err = taskProduct(tx, shop, action.ProductID, action.SKUID); err != nil {
			return nil, err
		}
		if _, err = requireBudget(tx, task, action); err != nil {
			return nil, err
		}
		execution := types.BusinessExecution{ShopID: shop, TaskID: task.ID, ActionID: action.ID, ApprovalID: approval.ID, Mode: "simulation", ParamsHash: action.ParamsHash}
		if err = tx.CreateBusinessExecution(&execution); err != nil {
			return nil, err
		}
		execution.Scenarios, err = simulationScenarios(action)
		if err != nil {
			return nil, err
		}
		for i := range execution.Scenarios {
			execution.Scenarios[i].ExecutionID = execution.ID
			if err = tx.CreateBusinessScenario(&execution.Scenarios[i]); err != nil {
				return nil, err
			}
		}
		if err = tx.UpdateBusinessAction(&action, "executed"); err != nil {
			return nil, err
		}
		next := execution.CreatedAt.Add(time.Duration(task.CheckEveryMinutes) * time.Minute)
		deadline := execution.CreatedAt.Add(time.Duration(task.ObservationDays) * 24 * time.Hour)
		if next.After(deadline) {
			next = deadline
		}
		if err = tx.UpdateBusinessTask(&task, map[string]any{"status": "observing", "version": task.Version + 1, "next_run_at": &next, "deadline": &deadline, "lease_token": "", "lease_until": nil, "retry_count": 0, "last_error": ""}); err != nil {
			return nil, err
		}
		return &execution, nil
	})
}
func (s *Service) PatchBusinessTask(ctx context.Context, shop, id uint, in types.BusinessTaskPatch, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		task, err := tx.GetBusinessTask(shop, id, true)
		if err != nil {
			return nil, err
		}
		if task.Version != in.Version {
			return nil, conflict("TASK_VERSION_CONFLICT", "任务已更新，请重新载入")
		}
		if task.Status == "completed" || task.Status == "canceled" {
			return nil, conflict("TASK_ENDED", "任务已经结束")
		}
		status := in.Status
		var next *time.Time
		if status == "paused" {
			if task.Status != "observing" {
				return nil, bad("仅观察中的任务可以暂停")
			}
		} else if status == "observing" {
			if task.Status != "paused" {
				return nil, bad("仅暂停任务可以继续")
			}
			now := time.Now()
			next = &now
		} else if status != "canceled" {
			return nil, bad("任务只能暂停、继续观察或取消")
		}
		if err = tx.UpdateBusinessTask(&task, map[string]any{"status": status, "version": task.Version + 1, "next_run_at": next, "lease_token": "", "lease_until": nil}); err != nil {
			return nil, err
		}
		return &task, nil
	})
}

func taskMeasurement(tx *repo.Repository, task types.BusinessTask, execution types.BusinessExecution, now time.Time) (types.BusinessObservation, error) {
	p, err := tx.GetProduct(task.ShopID, task.ProductID, false, true)
	if err != nil {
		return types.BusinessObservation{}, err
	}
	stock := p.Stock
	if task.SKUID != nil {
		sku, err := tx.GetSKU(task.ShopID, task.ProductID, *task.SKUID, false)
		if err != nil {
			return types.BusinessObservation{}, err
		}
		stock = sku.Stock
	}
	until := now
	if task.Deadline != nil && until.After(*task.Deadline) {
		until = *task.Deadline
	}
	orders, err := tx.CompletedOrders(task.ShopID, types.TimeRange{Start: execution.CreatedAt, End: until}, true, 0)
	if err != nil {
		return types.BusinessObservation{}, err
	}
	units := int64(0)
	for _, order := range orders {
		for _, item := range order.Items {
			if item.ProductID != task.ProductID {
				continue
			}
			if task.SKUID != nil && (item.SKUID == nil || *item.SKUID != *task.SKUID) {
				continue
			}
			units += int64(item.Quantity)
		}
	}
	return types.BusinessObservation{ShopID: task.ShopID, TaskID: task.ID, ExecutionID: execution.ID, PlanVersion: task.PlanVersion, Since: execution.CreatedAt, Until: until, ObservedAt: now, SalesUnits: units, Stock: stock, TargetReached: units >= int64(task.TargetUnits), Note: "同期实际成交快照，最多统计至观察截止，未扣退款；模拟不改变库存或现金，不能据此归因模拟效果"}, nil
}
func finishObservation(tx *repo.Repository, task *types.BusinessTask, observation *types.BusinessObservation) error {
	if err := tx.CreateBusinessObservation(observation); err != nil {
		return err
	}
	status := "observing"
	var next *time.Time
	if observation.TargetReached {
		status = "completed"
	} else if task.Deadline != nil && !observation.ObservedAt.Before(*task.Deadline) {
		status = "needs_replan"
	} else {
		at := observation.ObservedAt.Add(time.Duration(task.CheckEveryMinutes) * time.Minute)
		if task.Deadline != nil && at.After(*task.Deadline) {
			at = *task.Deadline
		}
		next = &at
	}
	return tx.UpdateBusinessTask(task, map[string]any{"status": status, "next_run_at": next, "version": task.Version + 1, "lease_token": "", "lease_until": nil, "retry_count": 0, "last_error": ""})
}
func (s *Service) ObserveBusinessTask(ctx context.Context, shop, id uint, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		task, err := tx.GetBusinessTask(shop, id, true)
		if err != nil {
			return nil, err
		}
		now := time.Now()
		if task.Status != "observing" {
			return nil, conflict("TASK_NOT_OBSERVING", "当前任务不在观察阶段")
		}
		if task.LeaseUntil != nil && now.Before(*task.LeaseUntil) {
			return nil, conflict("TASK_BUSY", "任务正在后台检查，请稍后刷新")
		}
		execution, err := tx.GetBusinessExecution(task.ActiveActionID)
		if err != nil {
			return nil, err
		}
		observation, err := taskMeasurement(tx, task, execution, now)
		if err != nil {
			return nil, err
		}
		observation.Source = "manual"
		if err = finishObservation(tx, &task, &observation); err != nil {
			return nil, err
		}
		return &observation, nil
	})
}
func (s *Service) GetBusinessObservation(ctx context.Context, shop, task, id uint) (types.Response, error) {
	value, err := s.repo.WithContext(ctx).GetBusinessObservation(shop, task, id)
	return types.Response{Data: value, Meta: taskMeta()}, err
}

func (s *Service) ProcessBusinessTasks(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 20 {
		limit = 10
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return 0, err
	}
	token := hex.EncodeToString(random[:])
	now := time.Now()
	tasks, err := s.repo.ClaimBusinessTasks(ctx, limit, token, now)
	if err != nil {
		return 0, err
	}
	for _, claimed := range tasks {
		var observation types.BusinessObservation
		err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
			execution, e := tx.GetBusinessExecution(claimed.ActiveActionID)
			if e != nil {
				return e
			}
			observation, e = taskMeasurement(tx, claimed, execution, time.Now())
			return e
		})
		commitErr := s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
			task, e := tx.GetBusinessTask(claimed.ShopID, claimed.ID, true)
			if e != nil {
				return e
			}
			if task.LeaseToken != token || task.Status != "observing" || task.PlanVersion != claimed.PlanVersion || task.LeaseUntil == nil || !time.Now().Before(*task.LeaseUntil) {
				return nil
			}
			if err != nil {
				retry := task.RetryCount + 1
				status := "observing"
				var next *time.Time
				if retry >= 3 {
					status = "failed"
				} else {
					at := time.Now().Add(time.Duration(1<<retry) * time.Minute)
					next = &at
				}
				return tx.UpdateBusinessTask(&task, map[string]any{"status": status, "retry_count": retry, "version": task.Version + 1, "next_run_at": next, "lease_token": "", "lease_until": nil, "last_error": "业务观测暂时失败，请检查商品与数据后重新规划"})
			}
			observation.Source = "scheduled"
			return finishObservation(tx, &task, &observation)
		})
		if commitErr != nil {
			return len(tasks), commitErr
		}
	}
	return len(tasks), nil
}
func (s *Service) RunBusinessTasks(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		_, _ = s.ProcessBusinessTasks(ctx, 10)
		if ctx.Err() != nil {
			return
		}
		_, _ = s.ProcessDueDecisionReviews(ctx, 10)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
