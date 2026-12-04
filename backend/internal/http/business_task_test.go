package http

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"context"
	"fmt"
	"testing"
	"time"
)

func TestBusinessTaskApprovalSimulationAndObservation(t *testing.T) {
	db, r, shop, foreign := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	input := map[string]any{"title": "验证通勤款", "objective": "观察同期成交", "product_id": p.ID, "sku_id": p.SKUs[0].ID, "target_units": 1, "budget_max": 100000, "observation_days": 7, "quantity": 10, "unit_cost": 5000, "sale_price": 10000, "assumed_sell_bps": 6000}
	task := dataAs[types.BusinessTask](t, call(t, r, "POST", base+"/business-tasks", input, "new-task", 201))
	get := func() types.BusinessTaskDetail {
		return dataAs[types.BusinessTaskDetail](t, call(t, r, "GET", fmt.Sprintf("%s/business-tasks/%d", base, task.ID), nil, "", 200))
	}
	detail := get()
	a := detail.Actions[0]
	if task.ActiveActionID != a.ID || detail.BudgetGate.Status != "unknown" {
		t.Fatal("missing action or unknown gate")
	}
	confirm := func() map[string]any {
		d := get()
		return map[string]any{"task_version": d.Version, "params_hash": d.Actions[0].ParamsHash}
	}
	approval := fmt.Sprintf("%s/business-actions/%d/approvals", base, a.ID)
	execute := fmt.Sprintf("%s/business-actions/%d/executions", base, a.ID)
	call(t, r, "POST", approval, confirm(), "", 409)
	profile := map[string]any{"version": 0, "available_cash": 200000, "minimum_cash_reserve": 50000, "max_trial_budget": 100000}
	call(t, r, "PUT", base+"/profile", profile, "", 200)
	call(t, r, "POST", approval, map[string]any{"task_version": task.Version, "params_hash": "wrong"}, "", 409)
	call(t, r, "POST", approval, confirm(), "approve-task", 200)
	// Approval is not permission to exceed a later, tighter cash constraint.
	profile["version"] = 1
	profile["max_trial_budget"] = 100
	call(t, r, "PUT", base+"/profile", profile, "", 200)
	call(t, r, "POST", execute, confirm(), "", 409)
	profile["version"] = 2
	profile["max_trial_budget"] = 100000
	call(t, r, "PUT", base+"/profile", profile, "", 200)
	body := confirm()
	response := call(t, r, "POST", execute, body, "execute-task", 200)
	execution := dataAs[types.BusinessExecution](t, response)
	if len(execution.Scenarios) != 3 || execution.Scenarios[1].Revenue != 60000 || execution.Scenarios[1].NetCashRecovery != 10000 || execution.Scenarios[0].NetCashRecovery != -50000 {
		t.Fatal("incorrect scenario math", response.Body.String())
	}
	if replay := call(t, r, "POST", execute, body, "execute-task", 200); replay.Body.String() != response.Body.String() {
		t.Fatal("execution replay changed")
	}
	unchanged := dataAs[types.ProductDetail](t, call(t, r, "GET", fmt.Sprintf("%s/products/%d", base, p.ID), nil, "", 200))
	if unchanged.Stock != p.Stock {
		t.Fatal("simulation changed inventory")
	}
	d := get()
	if d.Status != "observing" {
		t.Fatal("not observing")
	}
	call(t, r, "PATCH", fmt.Sprintf("%s/business-tasks/%d", base, task.ID), map[string]any{"version": d.Version, "status": "paused"}, "", 200)
	call(t, r, "POST", fmt.Sprintf("%s/business-tasks/%d/observations", base, task.ID), map[string]any{}, "", 409)
	d = get()
	call(t, r, "PATCH", fmt.Sprintf("%s/business-tasks/%d", base, task.ID), map[string]any{"version": d.Version, "status": "observing"}, "", 200)
	// Worker claims an expired lease, and skips a currently held lease.
	past := time.Now().Add(-time.Minute)
	future := time.Now().Add(time.Minute)
	db.Model(&types.BusinessTask{}).Where("id = ?", task.ID).Updates(map[string]any{"next_run_at": past, "lease_token": "old", "lease_until": future})
	svc := service.New(repo.New(db))
	n, err := svc.ProcessBusinessTasks(context.Background(), 10)
	if err != nil || n != 0 {
		t.Fatal("claimed live lease", n, err)
	}
	db.Model(&types.BusinessTask{}).Where("id = ?", task.ID).Update("lease_until", past)
	n, err = svc.ProcessBusinessTasks(context.Background(), 10)
	if err != nil || n != 1 {
		t.Fatal("did not recover lease", n, err)
	}
	d = get()
	if d.ObservationTotal != 1 || d.Observations[0].Source != "scheduled" || d.Observations[0].SalesUnits != 0 {
		t.Fatal("worker evidence missing")
	}
	customer := types.Customer{ShopID: shop.ID, Name: "任务观测顾客"}
	db.Create(&customer)
	call(t, r, "POST", base+"/orders", map[string]any{"customer_id": customer.ID, "status": "completed", "items": []any{map[string]any{"product_id": p.ID, "sku_id": p.SKUs[0].ID, "quantity": 1}}}, "", 201)
	obs := call(t, r, "POST", fmt.Sprintf("%s/business-tasks/%d/observations", base, task.ID), map[string]any{}, "observe-task", 201)
	call(t, r, "GET", obs.Header().Get("Location"), nil, "", 200)
	d = get()
	if d.Status != "completed" || d.Observations[0].SalesUnits != 1 {
		t.Fatal("goal did not complete")
	}
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/business-tasks/%d", foreign.ID, task.ID), nil, "", 404)
}

func TestBusinessTaskReplanInvalidatesApproval(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	call(t, r, "PUT", base+"/profile", map[string]any{"version": 0, "available_cash": 200000, "minimum_cash_reserve": 0, "max_trial_budget": 100000}, "", 200)
	input := map[string]any{"title": "版本绑定", "product_id": p.ID, "sku_id": p.SKUs[0].ID, "target_units": 1, "budget_max": 100000, "observation_days": 7, "quantity": 2, "unit_cost": 5000, "sale_price": 10000, "assumed_sell_bps": 6000}
	task := dataAs[types.BusinessTask](t, call(t, r, "POST", base+"/business-tasks", input, "", 201))
	get := func() types.BusinessTaskDetail {
		return dataAs[types.BusinessTaskDetail](t, call(t, r, "GET", fmt.Sprintf("%s/business-tasks/%d", base, task.ID), nil, "", 200))
	}
	d := get()
	a := d.Actions[0]
	call(t, r, "POST", fmt.Sprintf("%s/business-actions/%d/approvals", base, a.ID), map[string]any{"task_version": d.Version, "params_hash": a.ParamsHash}, "", 200)
	d = get()
	expired := time.Now().Add(-time.Minute)
	db.Model(&types.BusinessApproval{}).Where("action_id = ?", a.ID).Update("expires_at", expired)
	call(t, r, "POST", fmt.Sprintf("%s/business-actions/%d/executions", base, a.ID), map[string]any{"task_version": d.Version, "params_hash": a.ParamsHash}, "", 409)
	input["version"] = d.Version
	input["quantity"] = 3
	call(t, r, "POST", fmt.Sprintf("%s/business-tasks/%d/replans", base, task.ID), input, "", 200)
	d = get()
	if d.PlanVersion != 2 || len(d.Plans) != 2 || d.ActiveActionID == a.ID || d.Actions[0].Status != "draft" {
		t.Fatal("replan did not version action")
	}
	call(t, r, "POST", fmt.Sprintf("%s/business-actions/%d/executions", base, a.ID), map[string]any{"task_version": d.Version, "params_hash": a.ParamsHash}, "", 409)
	call(t, r, "POST", fmt.Sprintf("%s/business-actions/%d/executions", base, d.ActiveActionID), map[string]any{"task_version": d.Version, "params_hash": d.Actions[0].ParamsHash}, "", 409)
	// Late worker checks count sales only through the agreed observation cutoff.
	call(t, r, "POST", fmt.Sprintf("%s/business-actions/%d/approvals", base, d.ActiveActionID), map[string]any{"task_version": d.Version, "params_hash": d.Actions[0].ParamsHash}, "", 200)
	d = get()
	call(t, r, "POST", fmt.Sprintf("%s/business-actions/%d/executions", base, d.ActiveActionID), map[string]any{"task_version": d.Version, "params_hash": d.Actions[0].ParamsHash}, "", 200)
	since := time.Now().Add(-48 * time.Hour)
	cutoff := time.Now().Add(-24 * time.Hour)
	db.Model(&types.BusinessExecution{}).Where("action_id = ?", d.ActiveActionID).Update("created_at", since)
	db.Model(&types.BusinessTask{}).Where("id = ?", task.ID).Update("deadline", cutoff)
	customer := types.Customer{ShopID: shop.ID, Name: "截止后顾客"}
	db.Create(&customer)
	call(t, r, "POST", base+"/orders", map[string]any{"customer_id": customer.ID, "status": "completed", "items": []any{map[string]any{"product_id": p.ID, "sku_id": p.SKUs[0].ID, "quantity": 1}}}, "", 201)
	observed := dataAs[types.BusinessObservation](t, call(t, r, "POST", fmt.Sprintf("%s/business-tasks/%d/observations", base, task.ID), map[string]any{}, "", 201))
	if observed.SalesUnits != 0 || !observed.Until.Equal(cutoff.Truncate(time.Microsecond)) {
		t.Fatal("counted sales after deadline", observed)
	}
	if get().Status != "needs_replan" {
		t.Fatal("expired target did not request replan")
	}

}
