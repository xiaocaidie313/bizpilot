package http

import (
	"bizpilot/internal/types"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// Fixtures with completed sales must also go through shipment and receipt.
func createReceivedOrder(t *testing.T, r *gin.Engine, base string, body any, key string) *httptest.ResponseRecorder {
	t.Helper()
	created := call(t, r, "POST", base+"/orders", body, key, 201)
	order := dataAs[types.Order](t, created)
	path := fmt.Sprintf("%s/orders/%d", base, order.ID)
	var result *httptest.ResponseRecorder
	for _, status := range []string{"shipped", "delivered", "completed"} {
		result = call(t, r, "PATCH", path, gin.H{"status": status}, "", 200)
	}
	return result
}

func TestOrderPaymentDeliveryAndReceipt(t *testing.T) {
	db, router, shop, _ := inventorySignalFixture(t)
	base := fmt.Sprintf("/api/v1/shops/%d", shop.ID)
	product := dataAs[types.Product](t, call(t, router, "POST", base+"/products", gin.H{"title": "收货确认测试", "price": 1000, "stock": 0}, "", 201))
	receiveCost(t, router, base, product.ID, nil, 2, 600, "receipt-lifecycle-stock")
	customer := types.Customer{ShopID: shop.ID, Name: "收货确认顾客"}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	body := gin.H{"customer_id": customer.ID, "status": "completed", "items": []gin.H{{"product_id": product.ID, "quantity": 1}}}
	call(t, router, "POST", base+"/orders", body, "", 400)
	body["status"] = "waiting_payment"
	order := dataAs[types.Order](t, call(t, router, "POST", base+"/orders", body, "receipt-order", 201))
	path := fmt.Sprintf("%s/orders/%d", base, order.ID)
	patch := func(status string, code int) types.Order {
		t.Helper()
		return dataAs[types.Order](t, call(t, router, "PATCH", path, gin.H{"status": status}, "", code))
	}
	assertUnrecognized := func(want types.OrderStatus) {
		t.Helper()
		current := dataAs[types.Order](t, call(t, router, "GET", path, nil, "", 200))
		cost := dataAs[types.OrderCostView](t, call(t, router, "GET", path+"/cost", nil, "", 200))
		if current.Status != want || current.CompletedAt != nil || cost.Status != "not_completed" || cost.RecognizedSalesCost != nil || cost.GrossProfit != nil {
			t.Fatalf("premature receipt or profit confirmation: order=%+v cost=%+v", current, cost)
		}
		requireCost(t, cost.OriginalSalesCost, 600)
	}
	patch("shipped", 409)
	patch("delivered", 409)
	patch("completed", 409)
	assertUnrecognized(types.WaitingPayment)
	patch("processing", 200)
	patch("delivered", 409)
	patch("completed", 409)
	assertUnrecognized(types.Processing)
	patch("shipped", 200)
	patch("completed", 409)
	assertUnrecognized(types.Shipped)
	patch("delivered", 200)
	assertUnrecognized(types.Delivered)
	completed := patch("completed", 200)
	retry := patch("completed", 200)
	if completed.CompletedAt == nil || retry.CompletedAt == nil || !completed.CompletedAt.Equal(*retry.CompletedAt) {
		t.Fatal("receipt confirmation must set a stable completion timestamp")
	}
	patch("delivered", 409)
	patch("canceled", 409)
	cost := dataAs[types.OrderCostView](t, call(t, router, "GET", path+"/cost", nil, "", 200))
	requireCost(t, cost.RecognizedSalesCost, 600)
	requireCost(t, cost.NetSalesAmount, 1000)
	requireCost(t, cost.GrossProfit, 400)
	saved := dataAs[types.Product](t, call(t, router, "GET", fmt.Sprintf("%s/products/%d", base, product.ID), nil, "", 200))
	if saved.Stock != 1 {
		t.Fatal("state transitions changed reserved stock", saved.Stock)
	}
}
