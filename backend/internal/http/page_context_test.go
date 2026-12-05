package http

import (
	"bizpilot/agent/llm"
	dbpkg "bizpilot/internal/db"
	"bizpilot/internal/model"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestScopedConversationLazyResolutionAndLegacyHistory(t *testing.T) {
	db, r, shop, foreign := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	var ops []types.Opportunity
	for i := 0; i < 20; i++ {
		op := types.Opportunity{ShopID: shop.ID, Kind: "internal_growth", SourceID: uint(i + 900), Title: fmt.Sprintf("机会%d", i), Status: "discovered", Version: 1}
		if err := db.Create(&op).Error; err != nil {
			t.Fatal(err)
		}
		ops = append(ops, op)
	}
	var before, after int64
	db.Model(&types.Conversation{}).Count(&before)
	for _, op := range ops {
		res := call(t, r, "GET", fmt.Sprintf("%s/conversations/resolve?scope_type=opportunity&scope_id=%d", base, op.ID), nil, "", 200)
		if !strings.Contains(res.Body.String(), `"data":null`) {
			t.Fatal(res.Body.String())
		}
	}
	call(t, r, "GET", base+"/conversations/resolve?scope_type=global&scope_id=0", nil, "", 200)
	db.Model(&types.Conversation{}).Count(&after)
	if after != before {
		t.Fatal("viewing details created conversations")
	}
	ensure := func(kind string, id uint, key string) types.Conversation {
		return dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", types.Map{"scope_type": kind, "scope_id": id}, key, 201))
	}
	a := ensure("opportunity", ops[0].ID, "a-first")
	again := ensure("opportunity", ops[0].ID, "a-repeated")
	b := ensure("opportunity", ops[1].ID, "b-first")
	g := ensure("global", 0, "global-first")
	if a.ID != again.ID || a.ID == b.ID || a.ID == g.ID || a.OwnerID == 0 {
		t.Fatal("incorrect scoped conversation identity")
	}
	legacy := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", types.Map{"title": "旧混合会话"}, "", 201))
	legacy2 := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", types.Map{}, "", 201))
	if legacy.ID == legacy2.ID || legacy.ScopeID != nil {
		t.Fatal("legacy history was merged")
	}
	global := call(t, r, "GET", base+"/conversations?scope_type=global", nil, "", 200).Body.String()
	if !strings.Contains(global, "旧混合会话") || strings.Contains(global, `"scope_type":"opportunity"`) {
		t.Fatal("history filter leaked opportunity or lost legacy")
	}
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/conversations/%d", foreign.ID, a.ID), nil, "", 404)
	call(t, r, "GET", base+"/conversations/resolve?scope_type=global&scope_id=1", nil, "", 400)
	call(t, r, "GET", base+"/conversations/resolve?scope_type=opportunity&scope_id=99999999", nil, "", 404)
	var runs int64
	db.Model(&types.AgentRun{}).Where("shop_id = ?", shop.ID).Count(&runs)
	if runs != 0 {
		t.Fatal("navigation started agent")
	}
}

func TestPageContextOwnershipParentScopeAndAssumptions(t *testing.T) {
	db, r, shop, foreign := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	op := types.Opportunity{ShopID: shop.ID, Kind: "internal_growth", SourceID: p.ID, ProductID: &p.ID, Title: "当前机会", Status: "discovered", Version: 1}
	db.Create(&op)
	other := types.Opportunity{ShopID: shop.ID, Kind: "internal_growth", SourceID: p.ID + 100, Title: "另一机会", Status: "discovered", Version: 1}
	db.Create(&other)
	secret := types.Opportunity{ShopID: foreign.ID, Kind: "internal_growth", SourceID: 991, Title: "不可读"}
	db.Create(&secret)
	decision := types.DecisionRecord{ShopID: shop.ID, DecisionProposal: types.DecisionProposal{ProductID: p.ID, OpportunityID: &op.ID, Problem: "核对当前方案", Risks: []string{}}, Status: "pending"}
	if e := db.Create(&decision).Error; e != nil {
		t.Fatal(e)
	}
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests.Add(1)
		var in struct {
			Messages []struct{ Role, Content string }
		}
		json.NewDecoder(req.Body).Decode(&in)
		raw, _ := json.Marshal(in)
		if !strings.Contains(string(raw), "核对当前方案") || strings.Contains(string(raw), "客户端伪造标题") {
			t.Error("context name not normalized")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		localStreamChunk(w, types.Map{"role": "assistant", "content": "已读取当前行动方案上下文。"}, nil)
		localStreamChunk(w, types.Map{}, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	client, e := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local", Model: "local", Timeout: 5 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	r = NewRouter(service.New(repo.New(db), client))
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	c := dataAs[types.Conversation](t, call(t, r, "POST", base+"/conversations", types.Map{"scope_type": "opportunity", "scope_id": op.ID}, "", 201))
	path := fmt.Sprintf("%s/conversations/%d/chat", base, c.ID)
	send := func(key string, ctx types.Map, status int) {
		call(t, r, "POST", path, types.Map{"message": "还缺什么条件", "client_request_id": key, "context": ctx}, "", status)
	}
	ctx := types.Map{"shop_id": shop.ID, "module": "decisions", "path": "/decisions", "page": "decision_detail", "entity": types.Map{"type": "decision", "id": decision.ID, "name": "客户端伪造标题"}}
	send("action-context", ctx, 200)
	var run types.AgentRun
	db.Where("conversation_id = ?", c.ID).First(&run)
	var saved types.ChatContext
	json.Unmarshal([]byte(run.ContextJSON), &saved)
	if saved.RelatedOpportunityID == nil || *saved.RelatedOpportunityID != op.ID || saved.Entity == nil || saved.Entity.Name != decision.Problem {
		t.Fatal("action parent not restored", run.ContextJSON)
	}
	ctx["related_opportunity_id"] = other.ID
	send("forged-parent", ctx, 400)
	delete(ctx, "related_opportunity_id")
	ctx["entity"] = types.Map{"type": "opportunity", "id": other.ID}
	send("wrong-conversation", ctx, 409)
	ctx["entity"] = types.Map{"type": "opportunity", "id": secret.ID}
	send("foreign-object", ctx, 404)
	ctx["entity"] = types.Map{"type": "opportunity", "id": op.ID}
	ctx["simulation"] = types.Map{"status": "editing", "strategy": "purchase_simulation", "product_id": p.ID, "quantity": -1}
	send("invalid-assumption", ctx, 400)
	ctx["simulation"] = types.Map{"status": "editing", "strategy": "purchase_simulation", "product_id": p.ID, "sku_id": 99999999}
	send("foreign-sku", ctx, 404)
	ctx["entity"] = types.Map{"type": "decision", "id": decision.ID}
	ctx["simulation"] = types.Map{"status": "editing", "strategy": "observe_existing", "product_id": p.ID, "quantity": 0, "unit_cost": nil, "sale_price": nil, "budget_max": nil, "target_units": 17, "observation_days": 7, "assumed_sell_bps": 6000}
	send("valid-editable-assumptions", ctx, 200)
	var latest types.AgentRun
	db.Where("conversation_id = ?", c.ID).Order("id desc").First(&latest)
	var editable types.ChatContext
	json.Unmarshal([]byte(latest.ContextJSON), &editable)
	if editable.Simulation == nil || editable.Simulation.UnitCost != nil || editable.Simulation.TargetUnits == nil || *editable.Simulation.TargetUnits != 17 {
		t.Fatal("lost editable assumptions or unknown amount", latest.ContextJSON)
	}
	if requests.Load() != 2 {
		t.Fatal("invalid page context reached provider", requests.Load())
	}
}

func TestScopedConversationConcurrentFirstSend(t *testing.T) {
	dsn := os.Getenv("BIZPILOT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	conn, _ := db.DB()
	defer conn.Close()
	var name string
	db.Raw("select current_database()").Scan(&name)
	if !strings.HasPrefix(name, "bizpilot_rest_test_") {
		t.Fatal("unsafe database")
	}
	if e = dbpkg.AutoMigrate(db); e != nil {
		t.Fatal(e)
	}
	if e = dbpkg.Seed(db); e != nil {
		t.Fatal(e)
	}
	r := SetupRouter(db)
	shop := dataAs[types.Shop](t, call(t, r, "POST", "/api/v1/shops", types.Map{"name": "并发会话测试", "type": "clothing"}, "", 201))
	defer func() {
		var cs []types.Conversation
		db.Where("shop_id = ?", shop.ID).Find(&cs)
		for _, c := range cs {
			repo.New(db).DeleteConversationData(c.ID)
		}
		db.Exec("DELETE FROM owner_shops WHERE shop_id = ?", shop.ID)
		db.Delete(&types.Shop{}, shop.ID)
	}()
	var wg sync.WaitGroup
	ids := make(chan uint, 8)
	errs := make(chan string, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/shops/%d/conversations", shop.ID), strings.NewReader(`{"scope_type":"global","scope_id":0}`))
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			if res.Code != 201 {
				errs <- res.Body.String()
				return
			}
			var v struct{ Data types.Conversation }
			json.Unmarshal(res.Body.Bytes(), &v)
			ids <- v.Data.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	var first uint
	for id := range ids {
		if first == 0 {
			first = id
		}
		if first != id {
			t.Error("concurrent scope created duplicates")
		}
	}
	var count int64
	db.Model(&types.Conversation{}).Where("shop_id = ?", shop.ID).Count(&count)
	if count != 1 {
		t.Fatal("expected one canonical conversation", count)
	}
}
