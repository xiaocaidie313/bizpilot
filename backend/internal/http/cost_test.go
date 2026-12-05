package http

import (
	dbpkg "bizpilot/internal/db"
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func receiveCost(t *testing.T, r *gin.Engine, base string, product uint, sku *uint, quantity int, cost int64, key string) types.PurchaseOrder {
	t.Helper()
	p := dataAs[types.PurchaseOrder](t, call(t, r, "POST", base+"/purchase-orders", map[string]any{"supplier": "成本验收供应商", "items": []any{map[string]any{"product_id": product, "sku_id": sku, "quantity": quantity, "unit_cost": cost}}}, key+"-create", 201))
	path := fmt.Sprintf("%s/purchase-orders/%d", base, p.ID)
	call(t, r, "PATCH", path, map[string]any{"status": "ordered"}, key+"-order", 200)
	first := call(t, r, "POST", path+"/receipts", map[string]any{}, key+"-receive", 201)
	replay := call(t, r, "POST", path+"/receipts", map[string]any{}, key+"-receive", 201)
	if first.Body.String() != replay.Body.String() {
		t.Fatal("receipt idempotence changed")
	}
	return p
}
func costSale(t *testing.T, r *gin.Engine, base string, customer, product uint, sku *uint, quantity int, status string) types.Order {
	t.Helper()
	body := map[string]any{"customer_id": customer, "status": status, "items": []any{map[string]any{"product_id": product, "sku_id": sku, "quantity": quantity}}}
	if status == "completed" {
		body["status"] = "processing"
		return dataAs[types.Order](t, createReceivedOrder(t, r, base, body, ""))
	}
	return dataAs[types.Order](t, call(t, r, "POST", base+"/orders", body, "", 201))
}
func requireCost(t *testing.T, got *int64, expected int64) {
	t.Helper()
	if got == nil || *got != expected {
		t.Fatalf("expected cost %d, got %v", expected, got)
	}
}

func TestCostFIFOUnknownOpeningAndOriginalReturn(t *testing.T) {
	db, r, shop, foreign := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	sku := p.SKUs[0].ID // 2 opening units without a cost source
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	path := fmt.Sprintf("%s/products/%d/inventory-cost?sku_id=%d", base, p.ID, sku)
	var initialCount int64
	db.Model(&types.StockCostAccount{}).Where("shop_id = ?", shop.ID).Count(&initialCount)
	before := dataAs[types.ProductInventoryCost](t, call(t, r, "GET", path, nil, "", 200))
	var afterRead int64
	db.Model(&types.StockCostAccount{}).Where("shop_id = ?", shop.ID).Count(&afterRead)
	if before.UnknownQuantity != 2 || before.InventoryCost != nil || initialCount != afterRead {
		t.Fatal("read fabricated a cost or wrote an account", before)
	}
	receiveCost(t, r, base, p.ID, &sku, 3, 8000, "first")
	receiveCost(t, r, base, p.ID, &sku, 2, 9000, "second")
	stock := dataAs[types.ProductInventoryCost](t, call(t, r, "GET", path, nil, "", 200))
	if stock.Stock != 7 || stock.UnknownQuantity != 2 || stock.KnownQuantity != 5 || stock.KnownInventoryCost != 42000 || stock.InventoryCost != nil {
		t.Fatal("purchase overwrote unknown opening", stock)
	}
	customer := types.Customer{ShopID: shop.ID, Name: "成本测试客户"}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	o := costSale(t, r, base, customer.ID, p.ID, &sku, 4, "completed")
	c := o.Items[0].CostSnapshot
	if c == nil || c.UnknownQuantity != 2 || c.KnownQuantity != 2 || c.KnownCostAmount != 16000 || c.SalesCost != nil {
		t.Fatal("FIFO skipped unknown stock", c)
	}
	after := dataAs[types.ProductInventoryCost](t, call(t, r, "GET", path, nil, "", 200))
	requireCost(t, after.InventoryCost, 26000)
	if after.Stock != 3 || after.UnknownQuantity != 0 {
		t.Fatal(after)
	}
	profit := dataAs[types.ProfitSummary](t, call(t, r, "GET", fmt.Sprintf("%s/analytics/profit?product_id=%d&sku_id=%d", base, p.ID, sku), nil, "", 200))
	if profit.SalesCost != nil || profit.GrossProfit != nil || profit.UnknownCostUnits != 2 || profit.KnownSalesCost != 16000 {
		t.Fatal("partial costs shown as full margin", profit)
	}
	call(t, r, "POST", fmt.Sprintf("%s/orders/%d/refunds", base, o.ID), map[string]any{"amount": o.TotalPrice, "reason": "整单退货", "restock": true}, "return-first", 201)
	restored := dataAs[types.ProductInventoryCost](t, call(t, r, "GET", path, nil, "", 200))
	if restored.Stock != 7 || restored.KnownInventoryCost != 42000 || restored.UnknownQuantity != 2 {
		t.Fatal("return lost original allocation", restored)
	}
	original := dataAs[types.Order](t, call(t, r, "GET", fmt.Sprintf("%s/orders/%d", base, o.ID), nil, "", 200))
	if original.Items[0].CostSnapshot.SalesCost != nil || original.Items[0].CostSnapshot.KnownCostAmount != 16000 {
		t.Fatal("return rewrote immutable sale cost")
	}
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/products/%d/inventory-cost", foreign.ID, p.ID), nil, "", 404)
	call(t, r, "GET", fmt.Sprintf("/api/v1/shops/%d/orders/%d/cost", foreign.ID, o.ID), nil, "", 404)
	call(t, r, "GET", fmt.Sprintf("%s/products/%d/cost-batches?sku_id=999999", base, p.ID), nil, "", 404)
	call(t, r, "GET", path+"&unknown=1", nil, "", 400)
	call(t, r, "GET", path+"&sku_id=999", nil, "", 400)
	call(t, r, "GET", fmt.Sprintf("%s/orders/%d/cost?unknown=1", base, o.ID), nil, "", 400)
}

func TestCostKnownMarginRefundsAndCancellation(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	p := createSKUProduct(t, r, shop.ID)
	sku := p.SKUs[1].ID // empty SKU
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	receiveCost(t, r, base, p.ID, &sku, 2, 8000, "first")
	receiveCost(t, r, base, p.ID, &sku, 3, 9000, "second")
	customer := types.Customer{ShopID: shop.ID, Name: "已知成本顾客"}
	db.Create(&customer)
	o := costSale(t, r, base, customer.ID, p.ID, &sku, 4, "completed")
	requireCost(t, o.Items[0].CostSnapshot.SalesCost, 34000)
	receiveCost(t, r, base, p.ID, &sku, 2, 11000, "later-price")
	path := fmt.Sprintf("%s/analytics/profit?product_id=%d&sku_id=%d", base, p.ID, sku)
	profit := dataAs[types.ProfitSummary](t, call(t, r, "GET", path, nil, "", 200))
	requireCost(t, profit.SalesCost, 34000)
	requireCost(t, profit.GrossProfit, 29600)
	if profit.KnownCostUnits != 4 || profit.UnknownCostUnits != 0 || profit.CostCoverage == nil || *profit.CostCoverage != 1 {
		t.Fatal(profit)
	}
	call(t, r, "POST", fmt.Sprintf("%s/orders/%d/refunds", base, o.ID), map[string]any{"amount": 1000, "reason": "仅退款补偿", "restock": false}, "partial", 201)
	profit = dataAs[types.ProfitSummary](t, call(t, r, "GET", path, nil, "", 200))
	requireCost(t, profit.SalesCost, 34000)
	requireCost(t, profit.GrossProfit, 28600)
	call(t, r, "POST", fmt.Sprintf("%s/orders/%d/refunds", base, o.ID), map[string]any{"amount": o.TotalPrice - 1000, "reason": "最终整单退货", "restock": true}, "final-return", 201)
	view := dataAs[types.OrderCostView](t, call(t, r, "GET", fmt.Sprintf("%s/orders/%d/cost", base, o.ID), nil, "", 200))
	requireCost(t, view.OriginalSalesCost, 34000)
	requireCost(t, view.RecognizedSalesCost, 0)
	requireCost(t, view.GrossProfit, 0)
	if !view.Restocked || len(view.Items[0].Allocations) != 2 {
		t.Fatal("return audit incomplete", view)
	}
	// Cancellation returns the old 90 yuan unit, not the newer 110 yuan price.
	pending := costSale(t, r, base, customer.ID, p.ID, &sku, 1, "pending")
	requireCost(t, pending.Items[0].CostSnapshot.SalesCost, 9000)
	call(t, r, "PATCH", fmt.Sprintf("%s/orders/%d", base, pending.ID), map[string]any{"status": "canceled"}, "cancel", 200)
	call(t, r, "PATCH", fmt.Sprintf("%s/orders/%d", base, pending.ID), map[string]any{"status": "canceled"}, "cancel", 200)
	stock := dataAs[types.ProductInventoryCost](t, call(t, r, "GET", fmt.Sprintf("%s/products/%d/inventory-cost?sku_id=%d", base, p.ID, sku), nil, "", 200))
	requireCost(t, stock.InventoryCost, 65000)
	if stock.Stock != 7 {
		t.Fatal("cancel returned stock twice", stock)
	}
	// All-cost lookup does not claim the other 5 opening SKU units are valued.
	all := dataAs[types.ProductInventoryCost](t, call(t, r, "GET", fmt.Sprintf("%s/products/%d/inventory-cost", base, p.ID), nil, "", 200))
	if all.UnknownQuantity != 5 || all.InventoryCost != nil {
		t.Fatal(all)
	}
}

func TestCostZeroPriceManualUnknownAndHistory(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	p := dataAs[types.Product](t, call(t, r, "POST", base+"/products", map[string]any{"title": "零进价测试款", "price": 1000, "stock": 0}, "", 201))
	receiveCost(t, r, base, p.ID, nil, 2, 0, "free-receipt")
	customer := types.Customer{ShopID: shop.ID, Name: "零成本顾客"}
	db.Create(&customer)
	o := costSale(t, r, base, customer.ID, p.ID, nil, 1, "completed")
	requireCost(t, o.Items[0].CostSnapshot.SalesCost, 0)
	call(t, r, "POST", fmt.Sprintf("%s/orders/%d/refunds", base, o.ID), map[string]any{"amount": 1000, "reason": "不退货全额退款", "restock": false}, "", 201)
	v := dataAs[types.OrderCostView](t, call(t, r, "GET", fmt.Sprintf("%s/orders/%d/cost", base, o.ID), nil, "", 200))
	requireCost(t, v.RecognizedSalesCost, 0)
	adjust := dataAs[types.InventoryAdjustment](t, call(t, r, "POST", base+"/inventory-adjustments", map[string]any{"product_id": p.ID, "quantity_delta": 3, "reason": "restock"}, "manual", 201))
	if !adjust.CostTracked || adjust.UnknownCostQuantity != 3 || adjust.CostAmount != nil {
		t.Fatal("manual restock invented cost", adjust)
	}
	newSale := costSale(t, r, base, customer.ID, p.ID, nil, 2, "completed")
	if newSale.Items[0].CostSnapshot.KnownQuantity != 1 || newSale.Items[0].CostSnapshot.UnknownQuantity != 1 {
		t.Fatal("manual unknown FIFO incorrect")
	}
	now := time.Now()
	legacy := types.Order{ShopID: shop.ID, CustomerID: customer.ID, Status: types.Completed, TotalPrice: 1000, CompletedAt: &now, Source: "import", Items: []types.OrderItem{{ProductID: p.ID, ProductTitle: p.Title, Quantity: 1, UnitPrice: 1000}}}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	receiveCost(t, r, base, p.ID, nil, 2, 500, "future")
	old := dataAs[types.OrderCostView](t, call(t, r, "GET", fmt.Sprintf("%s/orders/%d/cost", base, legacy.ID), nil, "", 200))
	if old.OriginalSalesCost != nil || old.GrossProfit != nil || old.UnknownQuantity != 1 {
		t.Fatal("legacy cost backfilled", old)
	}
	call(t, r, "GET", fmt.Sprintf("%s/products/%d/inventory-cost?sku_id=1", base, p.ID), nil, "", 400)
}

func TestCostMixedOrderRefundAllocationAndDamage(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	products := []types.Product{}
	for i := 0; i < 2; i++ {
		p := dataAs[types.Product](t, call(t, r, "POST", base+"/products", map[string]any{"title": fmt.Sprintf("混合款%d", i), "price": 1000, "stock": 0}, "", 201))
		receiveCost(t, r, base, p.ID, nil, 3, 400, fmt.Sprintf("receipt%d", i))
		products = append(products, p)
	}
	customer := types.Customer{ShopID: shop.ID, Name: "混合顾客"}
	db.Create(&customer)
	o := dataAs[types.Order](t, createReceivedOrder(t, r, base, map[string]any{"customer_id": customer.ID, "status": "processing", "items": []any{map[string]any{"product_id": products[0].ID, "quantity": 1}, map[string]any{"product_id": products[1].ID, "quantity": 1}}}, ""))
	call(t, r, "POST", fmt.Sprintf("%s/orders/%d/refunds", base, o.ID), map[string]any{"amount": 500, "reason": "未分配明细的退款", "restock": false}, "", 201)
	whole := dataAs[types.ProfitSummary](t, call(t, r, "GET", base+"/analytics/profit", nil, "", 200))
	requireCost(t, whole.SalesCost, 800)
	requireCost(t, whole.GrossProfit, 700)
	partial := dataAs[types.ProfitSummary](t, call(t, r, "GET", fmt.Sprintf("%s/analytics/profit?product_id=%d", base, products[0].ID), nil, "", 200))
	requireCost(t, partial.SalesCost, 400)
	if partial.NetSalesAmount != nil || partial.GrossProfit != nil || partial.Status != "unknown_revenue_allocation" {
		t.Fatal("invented refund allocation", partial)
	}
	damage := dataAs[types.InventoryAdjustment](t, call(t, r, "POST", base+"/inventory-adjustments", map[string]any{"product_id": products[0].ID, "quantity_delta": -1, "reason": "damage"}, "damage", 201))
	requireCost(t, damage.CostAmount, 400)
	alloc := dataAs[[]types.StockCostAllocation](t, call(t, r, "GET", fmt.Sprintf("%s/inventory-adjustments/%d/cost-allocations", base, damage.ID), nil, "", 200))
	if len(alloc) != 1 || alloc[0].OrderItemID != nil {
		t.Fatal("damage became sales COGS", alloc)
	}
	call(t, r, "GET", fmt.Sprintf("%s/inventory-adjustments/%d/cost-allocations?unknown=1", base, damage.ID), nil, "", 400)
	call(t, r, "GET", base+"/analytics/profit?sku_id=1", nil, "", 400)
}

func TestCostLedgerFailureRollsBackWholeOrder(t *testing.T) {
	db, r, shop, _ := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	products := []types.Product{}
	for i := 0; i < 2; i++ {
		p := dataAs[types.Product](t, call(t, r, "POST", base+"/products", map[string]any{"title": fmt.Sprintf("回滚验收款%d", i), "price": 1000, "stock": 0}, "", 201))
		receiveCost(t, r, base, p.ID, nil, 1, 500, fmt.Sprintf("rollback%d", i))
		products = append(products, p)
	}
	customer := types.Customer{ShopID: shop.ID, Name: "回滚顾客"}
	db.Create(&customer)
	// Deliberately corrupt only this isolated fixture's second cost account.
	db.Model(&types.StockCostAccount{}).Where("shop_id = ? AND product_id = ?", shop.ID, products[1].ID).Update("quantity", 99)
	var beforeOrders, beforeAllocations int64
	db.Model(&types.Order{}).Where("shop_id = ?", shop.ID).Count(&beforeOrders)
	db.Model(&types.StockCostAllocation{}).Where("shop_id = ?", shop.ID).Count(&beforeAllocations)
	call(t, r, "POST", base+"/orders", map[string]any{"customer_id": customer.ID, "status": "processing", "items": []any{map[string]any{"product_id": products[0].ID, "quantity": 1}, map[string]any{"product_id": products[1].ID, "quantity": 1}}}, "rollback-order", 409)
	var afterOrders, afterAllocations int64
	db.Model(&types.Order{}).Where("shop_id = ?", shop.ID).Count(&afterOrders)
	db.Model(&types.StockCostAllocation{}).Where("shop_id = ?", shop.ID).Count(&afterAllocations)
	if beforeOrders != afterOrders || beforeAllocations != afterAllocations {
		t.Fatal("failed cost allocation left partial order or allocations")
	}
	first := dataAs[types.ProductInventoryCost](t, call(t, r, "GET", fmt.Sprintf("%s/products/%d/inventory-cost", base, products[0].ID), nil, "", 200))
	requireCost(t, first.InventoryCost, 500)
	if first.Stock != 1 {
		t.Fatal("cost failure did not roll back stock", first)
	}
}

func TestCostConcurrentSalesCannotSpendSameBatch(t *testing.T) {
	dsn := os.Getenv("BIZPILOT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	var name string
	if err = db.Raw("select current_database()").Scan(&name).Error; err != nil || !strings.HasPrefix(name, "bizpilot_rest_test_") {
		t.Fatal("requires isolated database")
	}
	if err = dbpkg.AutoMigrate(db); err != nil {
		t.Fatal(err)
	}
	if err = dbpkg.Seed(db); err != nil {
		t.Fatal(err)
	}
	r := SetupRouter(db)
	shop := dataAs[types.Shop](t, call(t, r, "POST", "/api/v1/shops", map[string]any{"name": "成本并发验收", "type": "clothing"}, "", 201))
	t.Cleanup(func() {
		err := db.Transaction(func(tx *gorm.DB) error {
			for _, table := range []any{&types.StockCostAllocation{}, &types.OrderItemCost{}, &types.StockCostBatch{}, &types.StockCostAccount{}, &types.InventoryAdjustment{}, &types.Refund{}} {
				if err := tx.Where("shop_id = ?", shop.ID).Delete(table).Error; err != nil {
					return err
				}
			}
			orderIDs := tx.Model(&types.Order{}).Select("id").Where("shop_id = ?", shop.ID)
			if err := tx.Where("order_id IN (?)", orderIDs).Delete(&types.OrderItem{}).Error; err != nil {
				return err
			}
			purchaseIDs := tx.Model(&types.PurchaseOrder{}).Select("id").Where("shop_id = ?", shop.ID)
			if err := tx.Where("purchase_order_id IN (?)", purchaseIDs).Delete(&types.PurchaseItem{}).Error; err != nil {
				return err
			}
			for _, table := range []any{&types.Order{}, &types.PurchaseReceipt{}, &types.PurchaseOrder{}, &types.Customer{}, &types.ProductSKU{}, &types.Product{}, &types.StoreProfile{}} {
				if err := tx.Unscoped().Where("shop_id = ?", shop.ID).Delete(table).Error; err != nil {
					return err
				}
			}
			if err := tx.Exec("DELETE FROM owner_shops WHERE shop_id = ?", shop.ID).Error; err != nil {
				return err
			}
			return tx.Delete(&types.Shop{}, shop.ID).Error
		})
		if err != nil {
			t.Errorf("isolated concurrent fixture cleanup: %v", err)
		}
	})
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	p := dataAs[types.Product](t, call(t, r, "POST", base+"/products", map[string]any{"title": "最后一件成本验收", "price": 1000, "stock": 0}, "", 201))
	receiveCost(t, r, base, p.ID, nil, 1, 500, "concurrent")
	customer := types.Customer{ShopID: shop.ID, Name: "并发成本顾客"}
	if err = db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"customer_id": customer.ID, "status": "processing", "items": []any{map[string]any{"product_id": p.ID, "quantity": 1}}})
	start := make(chan struct{})
	results := make(chan int, 2)
	var group sync.WaitGroup
	for i := 0; i < 2; i++ {
		group.Add(1)
		go func() { defer group.Done(); <-start; results <- request(r, "POST", base+"/orders", body, "").Code }()
	}
	close(start)
	group.Wait()
	close(results)
	created, conflicts := 0, 0
	for code := range results {
		if code == 201 {
			created++
		} else if code == 409 {
			conflicts++
		} else {
			t.Errorf("unexpected concurrent status %d", code)
		}
	}
	if created != 1 || conflicts != 1 {
		t.Fatal("same cost batch consumed twice")
	}
	v := dataAs[types.ProductInventoryCost](t, call(t, r, "GET", fmt.Sprintf("%s/products/%d/inventory-cost", base, p.ID), nil, "", 200))
	requireCost(t, v.InventoryCost, 0)
	var snapshots []types.OrderItemCost
	db.Where("shop_id = ?", shop.ID).Find(&snapshots)
	if v.Stock != 0 || len(snapshots) != 1 {
		t.Fatal("duplicate cost snapshot", snapshots)
	}
	requireCost(t, snapshots[0].SalesCost, 500)
}
