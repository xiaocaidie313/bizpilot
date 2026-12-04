package http

import (
	"bizpilot/agent/llm"
	dbpkg "bizpilot/internal/db"
	"bizpilot/internal/model"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func createSKUProduct(t *testing.T, router *gin.Engine, shop uint) types.ProductDetail {
	t.Helper()
	base := fmt.Sprintf("/api/v1/shops/%d/products", shop)
	p := dataAs[types.Product](t, call(t, router, "POST", base, map[string]any{"title": "通勤针织衫", "price": 15900, "has_variants": true, "skus": []any{
		map[string]any{"color": "黑色", "size": "M", "stock": 2}, map[string]any{"color": "黑色", "size": "L", "stock": 0}, map[string]any{"color": "白色", "size": "M", "stock": 3},
	}}, "", 201))
	return dataAs[types.ProductDetail](t, call(t, router, "GET", fmt.Sprintf("%s/%d", base, p.ID), nil, "", 200))
}

func TestSKUInventoryLifecycle(t *testing.T) {
	database, router, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, router, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	if p.Stock != 5 || len(p.SKUs) != 3 || p.SKUStockSummary.State != "partial_out_of_stock" || p.SKUStockSummary.OutOfStockCount != 1 {
		t.Fatalf("wrong registered evidence: %+v", p)
	}
	listed := dataAs[[]types.ProductSKU](t, call(t, router, "GET", fmt.Sprintf("%s/products/%d/skus", base, p.ID), nil, "", 200))
	if len(listed) != 3 {
		t.Fatal("missing registered specifications")
	}
	resource := dataAs[types.ProductSKU](t, call(t, router, "GET", fmt.Sprintf("%s/products/%d/skus/%d", base, p.ID, p.SKUs[0].ID), nil, "", 200))
	if resource.ID != p.SKUs[0].ID {
		t.Fatal("SKU resource returned wrong specification")
	}
	customer := types.Customer{ShopID: shop.ID, Name: "通勤女装顾客"}
	if err := database.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	orderBody := map[string]any{"customer_id": customer.ID, "items": []any{map[string]any{"product_id": p.ID, "sku_id": p.SKUs[0].ID, "quantity": 1}, map[string]any{"product_id": p.ID, "sku_id": p.SKUs[0].ID, "quantity": 1}, map[string]any{"product_id": p.ID, "sku_id": p.SKUs[2].ID, "quantity": 1}}}
	first := call(t, router, "POST", base+"/orders", orderBody, "sku-sale", 201)
	order := dataAs[types.Order](t, first)
	if len(order.Items) != 2 || order.TotalPrice != 47700 || order.Items[0].SKUID == nil || order.Items[0].Color != "黑色" || order.Items[0].Size != "M" || order.Items[0].Quantity != 2 {
		t.Fatal("SKU lines aggregated incorrectly", first.Body.String())
	}
	if replay := call(t, router, "POST", base+"/orders", orderBody, "sku-sale", 201); replay.Body.String() != first.Body.String() {
		t.Fatal("order replay changed")
	}
	get := func() types.ProductDetail {
		return dataAs[types.ProductDetail](t, call(t, router, "GET", fmt.Sprintf("%s/products/%d", base, p.ID), nil, "", 200))
	}
	after := get()
	if after.Stock != 2 || after.SKUs[0].Stock != 0 || after.SKUs[2].Stock != 2 {
		t.Fatal("wrong SKU deduction")
	}
	for i := 0; i < 2; i++ {
		call(t, router, "PATCH", fmt.Sprintf("%s/orders/%d", base, order.ID), map[string]any{"status": "canceled"}, "", 200)
	}
	if restored := get(); restored.Stock != 5 || restored.SKUs[0].Stock != 2 || restored.SKUs[2].Stock != 3 {
		t.Fatal("cancellation did not restore original SKUs exactly once")
	}
	completed := dataAs[types.Order](t, call(t, router, "POST", base+"/orders", map[string]any{"customer_id": customer.ID, "status": "completed", "items": []any{map[string]any{"product_id": p.ID, "sku_id": p.SKUs[2].ID, "quantity": 1}}}, "", 201))
	call(t, router, "POST", fmt.Sprintf("%s/orders/%d/refunds", base, completed.ID), map[string]any{"amount": 15900, "reason": "整单退回", "restock": true}, "sku-refund", 201)
	if restored := get(); restored.Stock != 5 || restored.SKUs[2].Stock != 3 {
		t.Fatal("refund restored wrong SKU")
	}
	adj := dataAs[types.InventoryAdjustment](t, call(t, router, "POST", base+"/inventory-adjustments", map[string]any{"product_id": p.ID, "sku_id": p.SKUs[1].ID, "quantity_delta": 2, "reason": "restock"}, "sku-restock", 201))
	if adj.SKUID == nil || *adj.SKUID != p.SKUs[1].ID || adj.SKUStockAfter == nil || *adj.SKUStockAfter != 2 || adj.StockAfter != 7 {
		t.Fatal("missing SKU ledger evidence")
	}
	added := dataAs[types.ProductSKU](t, call(t, router, "POST", fmt.Sprintf("%s/products/%d/skus", base, p.ID), map[string]any{"color": "白色", "size": "L", "stock": 1}, "sku-add", 201))
	if added.Stock != 1 || get().Stock != 8 {
		t.Fatal("adding SKU did not update aggregate")
	}
	// Parent soft deletion must not prevent exact original-SKU cancellation.
	last := dataAs[types.Order](t, call(t, router, "POST", base+"/orders", map[string]any{"customer_id": customer.ID, "items": []any{map[string]any{"product_id": p.ID, "sku_id": added.ID, "quantity": 1}}}, "", 201))
	call(t, router, "DELETE", fmt.Sprintf("%s/products/%d", base, p.ID), nil, "", 204)
	call(t, router, "PATCH", fmt.Sprintf("%s/orders/%d", base, last.ID), map[string]any{"status": "canceled"}, "", 200)
	var stored types.ProductSKU
	if err := database.First(&stored, added.ID).Error; err != nil || stored.Stock != 1 {
		t.Fatal("deleted product lost original SKU restock", err)
	}
}

func TestSKUValidationIsolationAndRollback(t *testing.T) {
	database, router, shop, foreign := inventorySignalFixture(t)
	p := createSKUProduct(t, router, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	customer := types.Customer{ShopID: shop.ID, Name: "试销顾客"}
	if err := database.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	other := types.Product{ShopID: foreign.ID, Title: "其他店衣服", HasVariants: true}
	if err := database.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	secret := types.ProductSKU{ShopID: foreign.ID, ProductID: other.ID, Color: "秘密颜色", Size: "XL", Stock: 10}
	if err := database.Create(&secret).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		line   map[string]any
		status int
	}{
		{map[string]any{"product_id": p.ID, "quantity": 1}, 400}, {map[string]any{"product_id": p.ID, "sku_id": 0, "quantity": 1}, 400},
		{map[string]any{"product_id": p.ID, "sku_id": secret.ID, "quantity": 1}, 404}, {map[string]any{"product_id": p.ID, "sku_id": p.SKUs[1].ID, "quantity": 1}, 409},
	} {
		call(t, router, "POST", base+"/orders", map[string]any{"customer_id": customer.ID, "items": []any{tc.line}}, "", tc.status)
	}
	call(t, router, "POST", base+"/inventory-adjustments", map[string]any{"product_id": p.ID, "quantity_delta": 1, "reason": "restock"}, "", 400)
	call(t, router, "POST", base+"/inventory-adjustments", map[string]any{"product_id": p.ID, "sku_id": secret.ID, "quantity_delta": 1, "reason": "restock"}, "", 404)
	path := fmt.Sprintf("%s/products/%d/skus", base, p.ID)
	for _, body := range []map[string]any{{"color": "", "size": "M", "stock": 0}, {"color": "黑色", "size": "M", "stock": 0}, {"color": "绿", "size": "S", "stock": -1}} {
		status := 400
		if body["color"] == "黑色" {
			status = 409
		}
		call(t, router, "POST", path, body, "", status)
	}
	call(t, router, "GET", fmt.Sprintf("/api/v1/shops/%d/products/%d/skus", foreign.ID, p.ID), nil, "", 404)
	var before int64
	database.Model(&types.Product{}).Where("shop_id = ?", shop.ID).Count(&before)
	call(t, router, "POST", base+"/products", map[string]any{"title": "重复规格应回滚", "price": 100, "has_variants": true, "skus": []any{map[string]any{"color": "白", "size": "M", "stock": 2}, map[string]any{"color": "白", "size": "M", "stock": 1}}}, "", 409)
	var after int64
	database.Model(&types.Product{}).Where("shop_id = ?", shop.ID).Count(&after)
	if after != before {
		t.Fatal("partial product survived invalid SKU creation")
	}
	detail := dataAs[types.ProductDetail](t, call(t, router, "GET", fmt.Sprintf("%s/products/%d", base, p.ID), nil, "", 200))
	if detail.Stock != 5 {
		t.Fatal("failed mutations changed inventory")
	}
}

func TestSKUAgentEvidence(t *testing.T) {
	database, router, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, router, shop.ID)
	var count atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		var body struct {
			Messages []struct{ Role, Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if body.Messages[len(body.Messages)-1].Role != "tool" {
			if !strings.Contains(body.Messages[0].Content, "未建档规格是未知") {
				t.Error("missing approved registered-only scope")
			}
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"sku-detail","type":"function","function":{"name":"get_product","arguments":"{\"product_id\":%d}"}}]},"finish_reason":"tool_calls"}]}`, p.ID)
			return
		}
		var result struct{ Data types.ProductDetail }
		if err := json.Unmarshal([]byte(body.Messages[len(body.Messages)-1].Content), &result); err != nil || len(result.Data.SKUs) != 3 || result.Data.SKUStockSummary == nil || result.Data.SKUStockSummary.State != "partial_out_of_stock" {
			t.Errorf("missing SKU evidence: %+v", result)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"本地模拟：整款5件，已建档黑色L为零库存，属于部分规格缺货；未建档尺码未知。"},"finish_reason":"stop"}]}`))
	}))
	defer upstream.Close()
	client, err := model.New(llm.Config{BaseURL: upstream.URL + "/v1", APIKey: "local-test", Model: "local-model", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	router = NewRouter(service.New(repo.New(database), client))
	response := request(router, "POST", fmt.Sprintf("/api/v1/shops/%d/chat/stream", shop.ID), []byte(fmt.Sprintf(`{"stream":true,"messages":[{"role":"user","content":"这款衣服哪些尺码缺货？"}],"context":{"shop_id":%d,"module":"products","path":"/products"}}`, shop.ID)), "")
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"sku_stock_summary"`) || !strings.Contains(response.Body.String(), "data: [DONE]") || count.Load() != 2 {
		t.Fatal("SKU Agent SSE flow failed", response.Body.String())
	}
}

func TestSKUCSVPreservesSpecifications(t *testing.T) {
	database, router, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, router, shop.ID)
	svc := service.New(repo.New(database))
	ctx := context.Background()
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	task := dataAs[types.DataTask](t, call(t, router, "POST", base+"/exports", map[string]any{"resource": "products"}, "", 202))
	if _, err := svc.ProcessNextTask(ctx); err != nil {
		t.Fatal(err)
	}
	file := call(t, router, "GET", fmt.Sprintf("%s/exports/%d/file", base, task.ID), nil, "", 200)
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(file.Body.String(), "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]string
	for _, record := range records[1:] {
		row := map[string]string{}
		for i, key := range records[0] {
			row[key] = record[i]
		}
		if row["title"] == p.Title {
			values = row
			break
		}
	}
	if values == nil || values["has_variants"] != "true" || !strings.Contains(values["skus_json"], "黑色") {
		t.Fatal("SKU export flattened clothing to scalar stock")
	}
	var content strings.Builder
	writer := csv.NewWriter(&content)
	_ = writer.Write(records[0])
	values["external_id"] = "sku-roundtrip"
	row := []string{}
	for _, key := range records[0] {
		row = append(row, values[key])
	}
	_ = writer.Write(row)
	writer.Flush()
	if _, err = svc.CreateImport(ctx, shop.ID, "products", []byte(content.String()), types.Mutation{Status: 202}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.ProcessNextTask(ctx); err != nil {
		t.Fatal(err)
	}
	var cloned types.Product
	if err = database.Where("shop_id = ? AND id <> ?", shop.ID, p.ID).First(&cloned).Error; err != nil || !cloned.HasVariants || cloned.Stock != 5 {
		t.Fatal("SKU import failed", err)
	}
	var skus []types.ProductSKU
	database.Where("product_id = ?", cloned.ID).Find(&skus)
	if len(skus) != 3 {
		t.Fatal("SKU import lost specifications")
	}
}

func TestSKUConcurrentOrdersDoNotOversell(t *testing.T) {
	dsn := os.Getenv("BIZPILOT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	database, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := database.DB()
	defer conn.Close()
	var name string
	database.Raw("select current_database()").Scan(&name)
	if !strings.HasPrefix(name, "bizpilot_rest_test_") {
		t.Fatal("unsafe database")
	}
	if err = dbpkg.AutoMigrate(database); err != nil {
		t.Fatal(err)
	}
	if err = dbpkg.Seed(database); err != nil {
		t.Fatal(err)
	}
	router := SetupRouter(database)
	shop := dataAs[types.Shop](t, call(t, router, "POST", "/api/v1/shops", map[string]any{"name": "SKU并发库存验收", "type": "clothing"}, "", 201))
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	p := dataAs[types.Product](t, call(t, router, "POST", base+"/products", map[string]any{"title": "最后一件黑色M", "price": 9900, "has_variants": true, "skus": []any{map[string]any{"color": "黑", "size": "M", "stock": 1}}}, "", 201))
	detail := dataAs[types.ProductDetail](t, call(t, router, "GET", fmt.Sprintf("%s/products/%d", base, p.ID), nil, "", 200))
	customers := []types.Customer{{ShopID: shop.ID, Name: "顾客一"}, {ShopID: shop.ID, Name: "顾客二"}}
	if err = database.Create(&customers).Error; err != nil {
		t.Fatal(err)
	}
	statuses := make(chan int, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, c := range customers {
		wg.Add(1)
		go func(id uint) {
			defer wg.Done()
			<-start
			body, _ := json.Marshal(map[string]any{"customer_id": id, "items": []any{map[string]any{"product_id": p.ID, "sku_id": detail.SKUs[0].ID, "quantity": 1}}})
			statuses <- request(router, "POST", base+"/orders", body, "").Code
		}(c.ID)
	}
	close(start)
	wg.Wait()
	close(statuses)
	success, insufficient := 0, 0
	for status := range statuses {
		if status == 201 {
			success++
		} else if status == 409 {
			insufficient++
		} else {
			t.Errorf("unexpected status %d", status)
		}
	}
	if success != 1 || insufficient != 1 {
		t.Fatal("last SKU was oversold", success, insufficient)
	}
	final := dataAs[types.ProductDetail](t, call(t, router, "GET", fmt.Sprintf("%s/products/%d", base, p.ID), nil, "", 200))
	if final.Stock != 0 || final.SKUs[0].Stock != 0 {
		t.Fatal("SKU aggregate diverged")
	}
}
