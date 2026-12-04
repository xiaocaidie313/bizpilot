package http

import (
	dbpkg "bizpilot/internal/db"
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func purchaseBody(product types.ProductDetail) map[string]any {
	return map[string]any{"supplier": "服装采购验收供应商", "note": "通勤服装补货", "expected_at": "2026-12-05T00:00:00+08:00", "items": []any{
		map[string]any{"product_id": product.ID, "sku_id": product.SKUs[0].ID, "quantity": 2, "unit_cost": 8000},
		map[string]any{"product_id": product.ID, "sku_id": product.SKUs[1].ID, "quantity": 3, "unit_cost": 8500},
	}}
}

func TestPurchaseLifecycleAndIdempotency(t *testing.T) {
	database, router, shop, _ := inventorySignalFixture(t)
	product := createSKUProduct(t, router, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	body := purchaseBody(product)
	created := call(t, router, "POST", base+"/purchase-orders", body, "purchase-create", 201)
	order := dataAs[types.PurchaseOrder](t, created)
	if order.Status != types.PurchaseDraft || order.TotalCost != 41500 || order.TotalQuantity != 5 || len(order.Items) != 2 || order.Items[1].Color != "黑色" || order.Items[1].Size != "L" {
		t.Fatal("wrong procurement snapshot", created.Body.String())
	}
	if replay := call(t, router, "POST", base+"/purchase-orders", body, "purchase-create", 201); replay.Body.String() != created.Body.String() {
		t.Fatal("draft replay changed")
	}
	path := fmt.Sprintf("%s/purchase-orders/%d", base, order.ID)
	call(t, router, "GET", created.Header().Get("Location"), nil, "", 200)
	getProduct := func() types.ProductDetail {
		return dataAs[types.ProductDetail](t, call(t, router, "GET", fmt.Sprintf("%s/products/%d", base, product.ID), nil, "", 200))
	}
	if getProduct().Stock != 5 {
		t.Fatal("draft increased inventory")
	}
	call(t, router, "POST", path+"/receipts", map[string]any{}, "", 409)
	call(t, router, "PATCH", path, map[string]any{"status": "received"}, "", 400)
	call(t, router, "PATCH", path, map[string]any{"status": "ordered"}, "purchase-order", 200)
	if getProduct().Stock != 5 {
		t.Fatal("ordered purchase increased on-hand inventory")
	}
	// Preserve purchase facts after the product is renamed or repriced.
	call(t, router, "PATCH", fmt.Sprintf("%s/products/%d", base, product.ID), map[string]any{"title": "改名后的针织衫", "price": 19900}, "", 200)
	received := call(t, router, "POST", path+"/receipts", map[string]any{}, "purchase-receive", 201)
	receipt := dataAs[types.PurchaseReceipt](t, received)
	if receipt.TotalCost != 41500 || receipt.TotalQuantity != 5 || receipt.ReceivedAt.IsZero() {
		t.Fatal("wrong cost receipt")
	}
	call(t, router, "GET", received.Header().Get("Location"), nil, "", 200)
	if replay := call(t, router, "POST", path+"/receipts", map[string]any{}, "purchase-receive", 201); replay.Body.String() != received.Body.String() {
		t.Fatal("receipt replay changed")
	}
	call(t, router, "POST", path+"/receipts", map[string]any{}, "another-receive-key", 409)
	call(t, router, "PATCH", path, map[string]any{"status": "canceled"}, "", 409)
	after := getProduct()
	if after.Stock != 10 || after.SKUs[0].Stock != 4 || after.SKUs[1].Stock != 3 {
		t.Fatal("wrong SKU receipt deduction/aggregate")
	}
	loaded := dataAs[types.PurchaseOrder](t, call(t, router, "GET", path, nil, "", 200))
	if loaded.Status != types.PurchaseReceived || loaded.OrderedAt == nil || loaded.ReceivedAt == nil || loaded.Receipt == nil || loaded.Items[0].ProductTitle != "通勤针织衫" || loaded.Items[0].UnitCost != 8000 {
		t.Fatal("purchase history was overwritten")
	}
	var movements []types.InventoryAdjustment
	if err := database.Where("shop_id = ? AND source = ? AND source_id = ?", shop.ID, "purchase_receipt", receipt.ID).Find(&movements).Error; err != nil {
		t.Fatal(err)
	}
	if len(movements) != 2 || movements[1].SKUID == nil || movements[1].SKUStockAfter == nil {
		t.Fatal("receipt not linked to SKU inventory movements")
	}
}

func TestPurchaseValidationFilterAndIsolation(t *testing.T) {
	database, router, shop, foreign := inventorySignalFixture(t)
	product := createSKUProduct(t, router, shop.ID)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	secretProduct := types.Product{ShopID: foreign.ID, Title: "外店商品", HasVariants: true}
	database.Create(&secretProduct)
	secret := types.ProductSKU{ShopID: foreign.ID, ProductID: secretProduct.ID, Color: "外店颜色", Size: "M", Stock: 1}
	database.Create(&secret)
	for _, item := range []map[string]any{
		{"product_id": product.ID, "quantity": 1, "unit_cost": 100},
		{"product_id": product.ID, "sku_id": product.SKUs[0].ID, "quantity": 1},
		{"product_id": product.ID, "sku_id": product.SKUs[0].ID, "quantity": 0, "unit_cost": 100},
		{"product_id": product.ID, "sku_id": product.SKUs[0].ID, "quantity": 1, "unit_cost": -1},
		{"product_id": product.ID, "sku_id": product.SKUs[0].ID, "quantity": 1, "unit_cost": 1.5},
	} {
		call(t, router, "POST", base+"/purchase-orders", map[string]any{"supplier": "供应商", "items": []any{item}}, "", 400)
	}
	call(t, router, "POST", base+"/purchase-orders", map[string]any{"supplier": "供应商", "items": []any{map[string]any{"product_id": product.ID, "sku_id": secret.ID, "quantity": 1, "unit_cost": 100}}}, "", 404)
	for _, raw := range []string{`{}`, `null`, `{"supplier":"x","items":[]}`, `{"supplier":"x","shop_id":999,"items":[]}`, `{"supplier":"x","expected_at":"tomorrow","items":[{}]}`} {
		response := request(router, "POST", base+"/purchase-orders", []byte(raw), "")
		if response.Code != 400 {
			t.Fatal("invalid payload accepted", raw, response.Code)
		}
	}
	order := dataAs[types.PurchaseOrder](t, call(t, router, "POST", base+"/purchase-orders", purchaseBody(product), "", 201))
	path := fmt.Sprintf("%s/purchase-orders/%d", base, order.ID)
	for _, query := range []string{"?status=unknown", "?page_size=101", "?sku_id=0", "?shop_id=1", "?status=draft&status=ordered", "?unknown=1"} {
		call(t, router, "GET", base+"/purchase-orders"+query, nil, "", 400)
	}
	list := dataAs[[]types.PurchaseOrder](t, call(t, router, "GET", fmt.Sprintf("%s/purchase-orders?sku_id=%d&status=draft", base, product.SKUs[0].ID), nil, "", 200))
	if len(list) != 1 || list[0].Items != nil {
		t.Fatal("list must return scoped summaries, not unbounded items")
	}
	empty := dataAs[[]types.PurchaseOrder](t, call(t, router, "GET", base+"/purchase-orders?sku_id=99999999", nil, "", 200))
	if len(empty) != 0 {
		t.Fatal("SKU filter ignored")
	}
	call(t, router, "GET", fmt.Sprintf("/api/v1/shops/%d/purchase-orders/%d", foreign.ID, order.ID), nil, "", 404)
	call(t, router, "POST", fmt.Sprintf("/api/v1/shops/%d/purchase-orders/%d/receipts", foreign.ID, order.ID), map[string]any{}, "", 404)
	call(t, router, "PATCH", path, map[string]any{"status": "canceled"}, "", 200)
	call(t, router, "POST", path+"/receipts", map[string]any{}, "", 409)
	call(t, router, "PATCH", path, map[string]any{"status": "ordered"}, "", 409)
}

func TestPurchaseReceiptRollsBackWholeOrder(t *testing.T) {
	database, router, shop, _ := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	product := createSKUProduct(t, router, shop.ID)
	second := types.Product{ShopID: shop.ID, Title: "库存已满的款式", Stock: 1000000000, Price: 100}
	if err := database.Create(&second).Error; err != nil {
		t.Fatal(err)
	}
	body := purchaseBody(product)
	body["items"] = []any{map[string]any{"product_id": product.ID, "sku_id": product.SKUs[0].ID, "quantity": 2, "unit_cost": 100}, map[string]any{"product_id": second.ID, "quantity": 1, "unit_cost": 100}}
	order := dataAs[types.PurchaseOrder](t, call(t, router, "POST", base+"/purchase-orders", body, "", 201))
	path := fmt.Sprintf("%s/purchase-orders/%d", base, order.ID)
	call(t, router, "PATCH", path, map[string]any{"status": "ordered"}, "", 200)
	call(t, router, "POST", path+"/receipts", map[string]any{}, "failed-receipt", 400)
	loaded := dataAs[types.PurchaseOrder](t, call(t, router, "GET", path, nil, "", 200))
	if loaded.Status != types.PurchaseOrdered || loaded.Receipt != nil || loaded.ReceivedAt != nil {
		t.Fatal("failed receipt changed purchase state")
	}
	var stored types.ProductSKU
	database.First(&stored, product.SKUs[0].ID)
	if stored.Stock != 2 {
		t.Fatal("first SKU increment survived second-line failure")
	}
	var count int64
	database.Model(&types.InventoryAdjustment{}).Where("shop_id = ? AND source = ?", shop.ID, "purchase_receipt").Count(&count)
	if count != 0 {
		t.Fatal("failed receipt left movements")
	}
	// A deleted product cannot be silently received, even though snapshots remain readable.
	call(t, router, "DELETE", fmt.Sprintf("%s/products/%d", base, second.ID), nil, "", 204)
	call(t, router, "POST", path+"/receipts", map[string]any{}, "", 404)
}

func TestPurchaseConcurrentReceiptOnce(t *testing.T) {
	dsn := os.Getenv("BIZPILOT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	database, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	var name string
	if err = database.Raw("SELECT current_database()").Scan(&name).Error; err != nil || !strings.HasPrefix(name, "bizpilot_rest_test_") {
		t.Fatal("requires safe isolated test database")
	}
	if err = dbpkg.AutoMigrate(database); err != nil {
		t.Fatal(err)
	}
	if err = dbpkg.Seed(database); err != nil {
		t.Fatal(err)
	}
	router := SetupRouter(database)
	shop := dataAs[types.Shop](t, call(t, router, "POST", "/api/v1/shops", map[string]any{"name": "采购并发入库验收", "type": "clothing"}, "", 201))
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	product := createSKUProduct(t, router, shop.ID)
	order := dataAs[types.PurchaseOrder](t, call(t, router, "POST", base+"/purchase-orders", purchaseBody(product), "", 201))
	path := fmt.Sprintf("%s/purchase-orders/%d", base, order.ID)
	call(t, router, "PATCH", path, map[string]any{"status": "ordered"}, "", 200)
	start := make(chan struct{})
	statuses := make(chan int, 2)
	var group sync.WaitGroup
	for i := 0; i < 2; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			statuses <- request(router, "POST", path+"/receipts", []byte(`{}`), "").Code
		}()
	}
	close(start)
	group.Wait()
	close(statuses)
	created, conflicts := 0, 0
	for status := range statuses {
		if status == 201 {
			created++
		} else if status == 409 {
			conflicts++
		} else {
			t.Errorf("unexpected receipt status %d", status)
		}
	}
	if created != 1 || conflicts != 1 {
		t.Fatal("concurrent receipt was not serialized")
	}
	response := call(t, router, "GET", fmt.Sprintf("%s/products/%d", base, product.ID), nil, "", 200)
	var envelope struct{ Data types.ProductDetail }
	if err = json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || envelope.Data.Stock != 10 {
		t.Fatal("receipt double-counted inventory")
	}
}
