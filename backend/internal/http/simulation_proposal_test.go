package http

import (
	"bizpilot/internal/types"
	"fmt"
	"strings"
	"testing"
)

func TestPreparedSimulationSourcesApprovalAndReplay(t *testing.T) {
	db, r, shop, foreign := inventorySignalFixture(t)
	product := createSKUProduct(t, r, shop.ID)
	sku := product.SKUs[0].ID
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	profile := map[string]any{"version": 0, "available_cash": 200000, "minimum_cash_reserve": 10000, "max_trial_budget": 80000}
	call(t, r, "PUT", base+"/profile", profile, "", 200)
	receiveCost(t, r, base, product.ID, &sku, 10, 6500, "proposal-stock")
	customer := types.Customer{ShopID: shop.ID, Name: "方案验证客户"}
	if e := db.Create(&customer).Error; e != nil {
		t.Fatal(e)
	}
	costSale(t, r, base, customer.ID, product.ID, &sku, 8, "completed")
	op := types.Opportunity{ShopID: shop.ID, Kind: "internal_growth", ProductID: &product.ID, SourceID: product.ID, Title: "增长验证", Status: "discovered", Version: 1, SignalActive: true}
	if e := db.Create(&op).Error; e != nil {
		t.Fatal(e)
	}
	path := fmt.Sprintf("%s/opportunities/%d", base, op.ID)
	p := dataAs[types.SimulationProposal](t, call(t, r, "GET", path+"/simulation-proposal", nil, "", 200))
	if p.Strategy != "purchase_simulation" || !p.CanStart || p.Params.SKUID == nil || *p.Params.SKUID != sku || p.CurrentUnits != 8 || p.Stock != 4 || p.Params.Quantity != 4 || p.Params.UnitCost == nil || *p.Params.UnitCost != 6500 || !strings.Contains(p.Sources["unit_cost"], "历史参考") {
		t.Fatalf("bad preparation: %+v", p)
	}
	// Preparation is read-only and stable across render times.
	p2 := dataAs[types.SimulationProposal](t, call(t, r, "GET", path+"/simulation-proposal", nil, "", 200))
	if p.Hash != p2.Hash {
		t.Fatal("clock changed approval hash")
	}
	var n int64
	db.Model(&types.BusinessTask{}).Where("shop_id = ?", shop.ID).Count(&n)
	if n != 0 {
		t.Fatal("preview wrote a task")
	}
	// Explicit reference example: 10 * 65, 60% at 129. No hardcoded Demo values in preparation.
	a := map[string]any{"quantity": 10, "unit_cost": 6500, "sale_price": 12900, "budget_max": 80000, "target_units": 5, "strategy": "purchase_simulation"}
	p = dataAs[types.SimulationProposal](t, call(t, r, "POST", path+"/simulation-preview", a, "", 200))
	if !p.CanStart || len(p.Scenarios) != 3 || p.Scenarios[0].SoldQuantity != 3 || p.Scenarios[1].SoldQuantity != 6 || p.Scenarios[2].SoldQuantity != 9 || p.Scenarios[1].PurchaseCost != 65000 || p.Scenarios[1].Revenue != 77400 || p.Scenarios[1].AssumedSoldGrossProfit != 38400 || p.Scenarios[1].NetCashRecovery != 12400 || p.Scenarios[1].RemainingCost != 26000 {
		t.Fatal("wrong reviewed scenarios", p)
	}
	call(t, r, "POST", path+"/simulation-start", map[string]any{"adjustments": a, "proposal_hash": "stale"}, "stale", 409)
	// Profile changes invalidate even explicit owner budget assumptions.
	profile["version"] = 1
	profile["max_trial_budget"] = 10000
	call(t, r, "PUT", base+"/profile", profile, "", 200)
	call(t, r, "POST", path+"/simulation-start", map[string]any{"adjustments": a, "proposal_hash": p.Hash}, "old-budget", 409)
	p = dataAs[types.SimulationProposal](t, call(t, r, "POST", path+"/simulation-preview", a, "", 200))
	if p.CanStart || p.BudgetGate.Status != "exceeds" {
		t.Fatal("bypassed store cash constraint")
	}
	call(t, r, "POST", path+"/simulation-start", map[string]any{"adjustments": a, "proposal_hash": p.Hash}, "insufficient-budget", 409)
	db.Model(&types.BusinessTask{}).Where("shop_id = ?", shop.ID).Count(&n)
	if n != 0 {
		t.Fatal("failed start leaked task")
	}
	profile["version"] = 2
	profile["max_trial_budget"] = 80000
	call(t, r, "PUT", base+"/profile", profile, "", 200)
	p = dataAs[types.SimulationProposal](t, call(t, r, "POST", path+"/simulation-preview", a, "", 200))
	body := map[string]any{"adjustments": a, "proposal_hash": p.Hash}
	response := call(t, r, "POST", path+"/simulation-start", body, "start-reviewed", 200)
	result := dataAs[types.SimulationStarted](t, response)
	if result.Kind != "task" || result.Status != "observing" {
		t.Fatal("did not start simulation", result)
	}
	if replay := call(t, r, "POST", path+"/simulation-start", body, "start-reviewed", 200); replay.Body.String() != response.Body.String() {
		t.Fatal("replay changed")
	}
	detail := dataAs[types.BusinessTaskDetail](t, call(t, r, "GET", fmt.Sprintf("%s/business-tasks/%d", base, result.ID), nil, "", 200))
	if detail.Status != "observing" || len(detail.Approvals) != 1 || len(detail.Executions) != 1 || detail.Executions[0].Scenarios[0].SoldQuantity != 3 || detail.Executions[0].Scenarios[2].SoldQuantity != 9 {
		t.Fatal("persisted execution differs from preview", detail)
	}
	unchanged := dataAs[types.ProductDetail](t, call(t, r, "GET", fmt.Sprintf("%s/products/%d", base, product.ID), nil, "", 200))
	if unchanged.SKUs[0].Stock != 4 {
		t.Fatal("simulation changed actual stock")
	}
	p = dataAs[types.SimulationProposal](t, call(t, r, "GET", path+"/simulation-proposal", nil, "", 200))
	if p.CanStart {
		t.Fatal("duplicate validation allowed")
	}
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/opportunities/%d/simulation-proposal", foreign.ID, op.ID), nil, "", 404)
}

func TestPreparedObservationAndUnknownCosts(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	product := createSKUProduct(t, r, shop.ID)
	op := types.Opportunity{ShopID: shop.ID, Kind: "internal_growth", ProductID: &product.ID, SourceID: product.ID, Title: "观察现货", Status: "discovered", Version: 1, SignalActive: true}
	if e := db.Create(&op).Error; e != nil {
		t.Fatal(e)
	}
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	path := fmt.Sprintf("%s/opportunities/%d", base, op.ID)
	p := dataAs[types.SimulationProposal](t, call(t, r, "GET", path+"/simulation-proposal", nil, "", 200))
	if p.Strategy != "observe_existing" || !p.CanStart || p.Params.Quantity != 0 || p.Params.BudgetMax == nil || *p.Params.BudgetMax != 0 || p.Params.SKUID != nil {
		t.Fatal("invented purchases or best SKU", p)
	}
	unknown := dataAs[types.SimulationProposal](t, call(t, r, "POST", path+"/simulation-preview", map[string]any{"strategy": "purchase_simulation", "quantity": 1, "sku_id": product.SKUs[0].ID}, "", 200))
	if unknown.Params.UnitCost != nil || unknown.Params.BudgetMax != nil || unknown.CanStart {
		t.Fatal("fabricated costs or budget", unknown)
	}
	call(t, r, "POST", path+"/simulation-preview", map[string]any{"strategy": "purchase_simulation", "quantity": 100000000, "unit_cost": 999999999999999}, "", 400)
	call(t, r, "POST", path+"/simulation-preview", map[string]any{"product_id": product.ID + 9999}, "", 400)
	body := map[string]any{"adjustments": map[string]any{}, "proposal_hash": p.Hash}
	response := call(t, r, "POST", path+"/simulation-start", body, "start-observe", 200)
	result := dataAs[types.SimulationStarted](t, response)
	if result.Kind != "decision" {
		t.Fatal(result)
	}
	decision := dataAs[types.DecisionView](t, call(t, r, "GET", fmt.Sprintf("%s/decisions/%d", base, result.ID), nil, "", 200))
	if decision.Status != "executed" || decision.ActionKind != "observe" || decision.Source != "prepared_observation" || decision.ApprovedParamsHash != decision.ParamsHash || decision.EvaluationDueAt == nil || !strings.Contains(string(decision.ActualAction), "system_observation_started") {
		t.Fatal("observation not scheduled truthfully", decision)
	}
	var n int64
	db.Model(&types.PurchaseOrder{}).Where("shop_id = ?", shop.ID).Count(&n)
	if n != 0 {
		t.Fatal("observation placed an order")
	}
	if replay := call(t, r, "POST", path+"/simulation-start", body, "start-observe", 200); replay.Body.String() != response.Body.String() {
		t.Fatal("observation duplicate replay")
	}
	p = dataAs[types.SimulationProposal](t, call(t, r, "GET", path+"/simulation-proposal", nil, "", 200))
	if p.CanStart {
		t.Fatal("active observation not detected")
	}
}
