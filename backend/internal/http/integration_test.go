package http

import (
	dbpkg "bizpilot/internal/db"
	"bizpilot/internal/types"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func request(router *gin.Engine, method, path string, body []byte, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	return w
}
func call(t *testing.T, r *gin.Engine, method, path string, body any, key string, status int) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	w := request(r, method, path, raw, key)
	if w.Code != status {
		t.Fatalf("%s %s: expected %d, got %d: %s", method, path, status, w.Code, w.Body.String())
	}
	if status != 204 && w.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing request ID")
	}
	return w
}
func dataAs[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var envelope struct {
		Data T `json:"data"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &envelope); e != nil {
		t.Fatal(e)
	}
	return envelope.Data
}
func upload(t *testing.T, r *gin.Engine, path, resource, content, key string, status int) *httptest.ResponseRecorder {
	t.Helper()
	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	_ = writer.WriteField("resource", resource)
	part, _ := writer.CreateFormFile("file", "input.csv")
	_, _ = io.WriteString(part, content)
	_ = writer.Close()
	req := httptest.NewRequest("POST", path, &b)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != status {
		t.Fatalf("upload: got %d: %s", w.Code, w.Body.String())
	}
	return w
}

// 真实 PostgreSQL 集成测试----只在显式指定的独立测试库中执行
func TestRESTIntegration(t *testing.T) {
	dsn := os.Getenv("BIZPILOT_TEST_DSN")
	if dsn == "" {
		t.Skip("set BIZPILOT_TEST_DSN to an isolated PostgreSQL database")
	}
	database, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal(e)
	}
	sqlDB, e := database.DB()
	if e != nil {
		t.Fatal(e)
	}
	defer sqlDB.Close()
	var name string
	if e = database.Raw("SELECT current_database()").Scan(&name).Error; e != nil {
		t.Fatal(e)
	}
	if !strings.HasPrefix(name, "bizpilot_rest_test_") {
		t.Fatal("integration test requires a dedicated bizpilot_rest_test_ database")
	}
	if e = dbpkg.AutoMigrate(database); e != nil {
		t.Fatal(e)
	}
	if e = dbpkg.Seed(database); e != nil {
		t.Fatal(e)
	}
	gin.SetMode(gin.TestMode)
	router := SetupRouter(database)
	shops := dataAs[[]types.Shop](t, call(t, router, "GET", "/api/v1/shops", nil, "", 200))
	if len(shops) != 1 {
		t.Fatalf("seed shops: %d", len(shops))
	}
	base := fmt.Sprintf("/api/v1/shops/%d", shops[0].ID)
	second := dataAs[types.Shop](t, call(t, router, "POST", "/api/v1/shops", gin.H{"name": "第二家店", "type": "food"}, "", 201))
	otherBase := fmt.Sprintf("/api/v1/shops/%d", second.ID)
	call(t, router, "PATCH", otherBase, gin.H{"description": "资料更新"}, "", 200)
	call(t, router, "GET", base, nil, "", 200)
	foreign := types.Shop{Name: "其他账号的店", Type: types.FoodShop}
	if e = database.Create(&foreign).Error; e != nil {
		t.Fatal(e)
	}
	call(t, router, "GET", fmt.Sprintf("/api/v1/shops/%d", foreign.ID), nil, "", 404)
	product := dataAs[types.Product](t, call(t, router, "POST", base+"/products", gin.H{"title": "咖啡", "price": 500, "stock": 10}, "", 201))
	productPath := fmt.Sprintf("%s/products/%d", base, product.ID)
	call(t, router, "PATCH", productPath, gin.H{"title": "新咖啡", "price": 700}, "", 200)
	call(t, router, "PATCH", productPath, gin.H{"stock": 100}, "", 400)
	call(t, router, "GET", base+"/products?keyword="+url.QueryEscape("咖啡")+"&stock_lte=10&sort=price&order=asc", nil, "", 200)
	call(t, router, "GET", base+"/products?sort=price%3BDROP", nil, "", 400)
	call(t, router, "GET", base+"/products?page_size=101", nil, "", 400)
	call(t, router, "GET", fmt.Sprintf("%s/products/%d", otherBase, product.ID), nil, "", 404)
	customer := dataAs[types.Customer](t, call(t, router, "POST", base+"/customers", gin.H{"name": "小李", "email": "li@example.test", "phone": "10001"}, "", 201))
	customer2 := dataAs[types.Customer](t, call(t, router, "POST", base+"/customers", gin.H{"name": "小王"}, "", 201))
	call(t, router, "POST", otherBase+"/customers", gin.H{"name": "另一店同手机号", "phone": "10001"}, "", 201)
	customerPath := fmt.Sprintf("%s/customers/%d", base, customer.ID)
	call(t, router, "PATCH", customerPath, gin.H{"email": nil, "address": "测试地址"}, "", 200)
	call(t, router, "GET", customerPath, nil, "", 200)
	call(t, router, "GET", base+"/customers?keyword="+url.QueryEscape("小李"), nil, "", 200)
	body := gin.H{"customer_id": customer.ID, "items": []gin.H{{"product_id": product.ID, "quantity": 2}}}
	order := dataAs[types.Order](t, call(t, router, "POST", base+"/orders", body, "order-one", 201))
	orderPath := fmt.Sprintf("%s/orders/%d", base, order.ID)
	if order.TotalPrice != 1400 || len(order.Items) != 1 {
		t.Fatalf("order amount/snapshot: %+v", order)
	}
	replay := dataAs[types.Order](t, call(t, router, "POST", base+"/orders", body, "order-one", 201))
	if replay.ID != order.ID {
		t.Fatal("idempotent replay created another order")
	}
	call(t, router, "POST", base+"/orders", gin.H{"customer_id": customer.ID, "items": []gin.H{{"product_id": product.ID, "quantity": 3}}}, "order-one", 409)
	call(t, router, "PATCH", productPath, gin.H{"title": "后来改名", "price": 900}, "", 200)
	snapshot := dataAs[types.Order](t, call(t, router, "GET", orderPath, nil, "", 200))
	if snapshot.Items[0].UnitPrice != 700 || snapshot.Items[0].ProductTitle != "新咖啡" {
		t.Fatal("historical snapshot changed")
	}
	completed := dataAs[types.Order](t, call(t, router, "PATCH", orderPath, gin.H{"status": "completed"}, "", 200))
	same := dataAs[types.Order](t, call(t, router, "PATCH", orderPath, gin.H{"status": "completed"}, "", 200))
	if completed.CompletedAt == nil || !completed.CompletedAt.Equal(*same.CompletedAt) {
		t.Fatal("completion timestamp changed on retry")
	}
	call(t, router, "PATCH", orderPath, gin.H{"status": "canceled"}, "", 409)
	review := dataAs[types.Review](t, call(t, router, "POST", orderPath+"/reviews", gin.H{"rating": 2, "comment": "等待较久"}, "", 201))
	reviewPath := fmt.Sprintf("%s/reviews/%d", base, review.ID)
	call(t, router, "POST", orderPath+"/reviews", gin.H{"rating": 4}, "", 409)
	call(t, router, "PATCH", reviewPath, gin.H{"rating": 5}, "", 200)
	call(t, router, "GET", reviewPath, nil, "", 200)
	call(t, router, "GET", base+"/reviews?rating=5", nil, "", 200)
	overview := dataAs[struct {
		Current salesSummary `json:"current"`
	}](t, call(t, router, "GET", base+"/analytics/overview", nil, "", 200))
	if overview.Current.SalesAmount != 1400 || overview.Current.OrderCount != 1 {
		t.Fatalf("incorrect overview: %+v", overview)
	}
	for _, path := range []string{"/analytics/sales-trend?group_by=day", "/analytics/sales-trend?group_by=week", "/analytics/sales-trend?group_by=month", "/analytics/product-rankings?sort=sales_amount", "/analytics/customer-summary", "/analytics/customer-rankings", "/analytics/inventory-summary", "/analytics/review-summary"} {
		call(t, router, "GET", base+path, nil, "", 200)
	}
	call(t, router, "GET", customerPath+"/orders", nil, "", 200)
	call(t, router, "GET", customerPath+"/purchase-summary", nil, "", 200)
	call(t, router, "GET", customerPath+"/product-preferences", nil, "", 200)
	call(t, router, "GET", base+"/analytics/overview?start_at=2026-11-01", nil, "", 400)
	cancelOrder := dataAs[types.Order](t, call(t, router, "POST", base+"/orders", gin.H{"customer_id": customer.ID, "items": []gin.H{{"product_id": product.ID, "quantity": 1}}}, "", 201))
	cancelPath := fmt.Sprintf("%s/orders/%d", base, cancelOrder.ID)
	call(t, router, "PATCH", cancelPath, gin.H{"status": "canceled"}, "", 200)
	call(t, router, "PATCH", cancelPath, gin.H{"status": "canceled"}, "", 200)
	adjustment := gin.H{"product_id": product.ID, "quantity_delta": 5, "reason": "restock", "note": "补货"}
	adjust := dataAs[types.InventoryAdjustment](t, call(t, router, "POST", base+"/inventory-adjustments", adjustment, "adjust-one", 201))
	call(t, router, "POST", base+"/inventory-adjustments", adjustment, "adjust-one", 201)
	call(t, router, "GET", fmt.Sprintf("%s/inventory-adjustments/%d", base, adjust.ID), nil, "", 200)
	call(t, router, "GET", base+"/inventory-adjustments?reason=restock", nil, "", 200)
	call(t, router, "POST", base+"/inventory-adjustments", gin.H{"product_id": product.ID, "quantity_delta": -100, "reason": "damage"}, "", 409)
	partial := gin.H{"amount": 400, "reason": "差价"}
	refund := dataAs[types.Refund](t, call(t, router, "POST", orderPath+"/refunds", partial, "refund-one", 201))
	again := dataAs[types.Refund](t, call(t, router, "POST", orderPath+"/refunds", partial, "refund-one", 201))
	if refund.ID != again.ID {
		t.Fatal("refund replay duplicated record")
	}
	call(t, router, "POST", orderPath+"/refunds", gin.H{"amount": 2000, "reason": "超额"}, "", 409)
	call(t, router, "DELETE", productPath, nil, "", 204)
	call(t, router, "GET", productPath, nil, "", 404)
	call(t, router, "POST", orderPath+"/refunds", gin.H{"amount": 1000, "reason": "退回商品", "restock": true}, "refund-final", 201)
	call(t, router, "GET", orderPath+"/refunds", nil, "", 200)
	net := dataAs[struct {
		Current salesSummary `json:"current"`
		Net     int64        `json:"net_sales_amount"`
		Refunds int64        `json:"refund_amount"`
	}](t, call(t, router, "GET", base+"/analytics/overview", nil, "", 200))
	if net.Current.SalesAmount != 1400 || net.Net != 0 || net.Refunds != 1400 {
		t.Fatalf("refund/gross/net calculation mismatch: %+v", net)
	}
	var restored types.Product
	if e = database.Unscoped().First(&restored, product.ID).Error; e != nil {
		t.Fatal(e)
	}
	if restored.Stock != 15 {
		t.Fatalf("stock was restored more than once: %d", restored.Stock)
	}
	call(t, router, "GET", orderPath, nil, "", 200)
	raceProduct := dataAs[types.Product](t, call(t, router, "POST", base+"/products", gin.H{"title": "最后一件", "price": 100, "stock": 1}, "", 201))
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i, customerID := range []uint{customer.ID, customer2.ID} {
		wg.Add(1)
		go func(index int, cid uint) {
			defer wg.Done()
			raw, _ := json.Marshal(gin.H{"customer_id": cid, "items": []gin.H{{"product_id": raceProduct.ID, "quantity": 1}}})
			codes <- request(router, "POST", base+"/orders", raw, fmt.Sprintf("race-%d", index)).Code
		}(i, customerID)
	}
	wg.Wait()
	close(codes)
	successes, conflicts := 0, 0
	for code := range codes {
		if code == 201 {
			successes++
		} else if code == 409 {
			conflicts++
		} else {
			t.Fatalf("unexpected race code %d", code)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatal("concurrent stock check failed")
	}
	// 同一个幂等键并发提交----两个成功响应指向同一个订单
	idemProduct := dataAs[types.Product](t, call(t, router, "POST", base+"/products", gin.H{"title": "并发重放", "price": 200, "stock": 2}, "", 201))
	results := make(chan *httptest.ResponseRecorder, 2)
	rawReplay, _ := json.Marshal(gin.H{"customer_id": customer.ID, "items": []gin.H{{"product_id": idemProduct.ID, "quantity": 1}}})
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- request(router, "POST", base+"/orders", rawReplay, "same-concurrent-key")
		}()
	}
	wg.Wait()
	close(results)
	var replayID uint
	for result := range results {
		if result.Code != 201 {
			t.Fatalf("concurrent replay failed: %s", result.Body.String())
		}
		o := dataAs[types.Order](t, result)
		if replayID != 0 && o.ID != replayID {
			t.Fatal("concurrent replay created multiple orders")
		}
		replayID = o.ID
	}
	var idemAfter types.Product
	database.First(&idemAfter, idemProduct.ID)
	if idemAfter.Stock != 1 {
		t.Fatal("concurrent replay deducted stock twice")
	}
	csvInput := "external_id,title,price,stock\nmilk-001,牛奶,350,20\nbad-001,错误价格,-1,2\n"
	task := dataAs[types.DataTask](t, upload(t, router, base+"/imports", "products", csvInput, "import-one", 202))
	if _, e = ProcessNextTask(context.Background(), database); e != nil {
		t.Fatal(e)
	}
	importPath := fmt.Sprintf("%s/imports/%d", base, task.ID)
	done := dataAs[types.DataTask](t, call(t, router, "GET", importPath, nil, "", 200))
	if done.SuccessCount != 1 || done.FailureCount != 1 || done.Status != "completed" {
		t.Fatalf("import counts: %+v", done)
	}
	call(t, router, "GET", importPath+"/errors", nil, "", 200)
	call(t, router, "GET", base+"/imports", nil, "", 200)
	call(t, router, "GET", fmt.Sprintf("%s/imports/%d", otherBase, task.ID), nil, "", 404)
	upload(t, router, base+"/imports", "products", csvInput, "import-two", 202)
	if _, e = ProcessNextTask(context.Background(), database); e != nil {
		t.Fatal(e)
	}
	var milk types.Product
	if e = database.Where("shop_id = ? AND title = ?", shops[0].ID, "牛奶").First(&milk).Error; e != nil {
		t.Fatal(e)
	}
	var milkCount int64
	database.Model(&types.Product{}).Where("shop_id = ? AND title = ?", shops[0].ID, "牛奶").Count(&milkCount)
	if milkCount != 1 {
		t.Fatal("external_id did not deduplicate import")
	}
	var historicalCSV bytes.Buffer
	csvWriter := csv.NewWriter(&historicalCSV)
	_ = csvWriter.Write([]string{"external_id", "customer_id", "status", "completed_at", "items_json"})
	items, _ := json.Marshal([]historicalLine{{ProductID: milk.ID, ProductTitle: "历史牛奶", Quantity: 3, UnitPrice: 100}})
	_ = csvWriter.Write([]string{"history-one", formattedID(customer.ID), "completed", time.Now().Add(-48 * time.Hour).Format(time.RFC3339), string(items)})
	csvWriter.Flush()
	upload(t, router, base+"/imports", "orders", historicalCSV.String(), "history-one", 202)
	if _, e = ProcessNextTask(context.Background(), database); e != nil {
		t.Fatal(e)
	}
	var after types.Product
	database.First(&after, milk.ID)
	if after.Stock != 20 {
		t.Fatal("historical import changed current inventory")
	}
	export := dataAs[types.DataTask](t, call(t, router, "POST", base+"/exports", gin.H{"resource": "orders", "filters": gin.H{"status": "completed"}}, "", 202))
	exportPath := fmt.Sprintf("%s/exports/%d", base, export.ID)
	call(t, router, "GET", exportPath+"/file", nil, "", 409)
	if _, e = ProcessNextTask(context.Background(), database); e != nil {
		t.Fatal(e)
	}
	call(t, router, "GET", exportPath, nil, "", 200)
	file := call(t, router, "GET", exportPath+"/file", nil, "", 200)
	if !strings.Contains(file.Body.String(), "completed_at") {
		t.Fatal("missing export header")
	}
	call(t, router, "POST", base+"/exports", gin.H{"resource": "products", "filters": gin.H{"sort": "bad"}}, "", 400)
	call(t, router, "DELETE", reviewPath, nil, "", 204)
	call(t, router, "GET", reviewPath, nil, "", 404)
	call(t, router, "DELETE", customerPath, nil, "", 204)
	call(t, router, "GET", orderPath, nil, "", 200)
	// 时间范围左闭右开----本地零点、上期比较和复购指标使用相同订单集合
	metricShop := dataAs[types.Shop](t, call(t, router, "POST", "/api/v1/shops", gin.H{"name": "时间边界店铺", "type": "food"}, "", 201))
	metricBase := fmt.Sprintf("/api/v1/shops/%d", metricShop.ID)
	metricCustomer := dataAs[types.Customer](t, call(t, router, "POST", metricBase+"/customers", gin.H{"name": "边界客户"}, "", 201))
	metricProduct := dataAs[types.Product](t, call(t, router, "POST", metricBase+"/products", gin.H{"title": "边界商品", "price": 200, "stock": 10}, "", 201))
	loc, _ := time.LoadLocation("Asia/Shanghai")
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 1)
	for _, item := range []struct {
		when     time.Time
		quantity int
	}{{start.Add(-time.Microsecond), 1}, {start, 2}, {end.Add(-time.Microsecond), 1}, {end, 1}} {
		o := dataAs[types.Order](t, call(t, router, "POST", metricBase+"/orders", gin.H{"customer_id": metricCustomer.ID, "status": "completed", "items": []gin.H{{"product_id": metricProduct.ID, "quantity": item.quantity}}}, "", 201))
		if e = database.Model(&types.Order{}).Where("id = ?", o.ID).Update("completed_at", item.when).Error; e != nil {
			t.Fatal(e)
		}
	}
	query := url.Values{"start_at": {start.Format(time.RFC3339)}, "end_at": {end.Format(time.RFC3339)}, "timezone": {"Asia/Shanghai"}}.Encode()
	metrics := dataAs[struct {
		Current  salesSummary `json:"current"`
		Previous salesSummary `json:"previous"`
	}](t, call(t, router, "GET", metricBase+"/analytics/overview?"+query, nil, "", 200))
	if metrics.Current.SalesAmount != 600 || metrics.Current.OrderCount != 2 || metrics.Previous.SalesAmount != 200 || metrics.Current.AverageOrderValue == nil || *metrics.Current.AverageOrderValue != 300 {
		t.Fatalf("time boundary aggregation failed: %+v", metrics)
	}
	trend := dataAs[[]struct {
		Sales int64 `json:"sales_amount"`
		Count int   `json:"order_count"`
	}](t, call(t, router, "GET", metricBase+"/analytics/sales-trend?"+query, nil, "", 200))
	if len(trend) != 1 || trend[0].Sales != 600 || trend[0].Count != 2 {
		t.Fatal("trend uses a different completed time range")
	}
	clientStats := dataAs[struct {
		Old    int      `json:"returning_customer_count"`
		Repeat int      `json:"repeat_customer_count"`
		Rate   *float64 `json:"repeat_purchase_rate"`
	}](t, call(t, router, "GET", metricBase+"/analytics/customer-summary?"+query, nil, "", 200))
	if clientStats.Old != 1 || clientStats.Repeat != 1 || clientStats.Rate == nil || *clientStats.Rate != 100 {
		t.Fatalf("customer cohort statistics failed: %+v", clientStats)
	}
	// 演示种子重复执行----不会重复生成商品和成交
	if e = SeedDemo(database); e != nil {
		t.Fatal(e)
	}
	var before int64
	database.Model(&types.Order{}).Count(&before)
	if e = SeedDemo(database); e != nil {
		t.Fatal(e)
	}
	var afterCount int64
	database.Model(&types.Order{}).Count(&afterCount)
	if before != afterCount {
		t.Fatal("demo seed is not idempotent")
	}
	// 重启后台处理器后----新任务应自动完成
	last := dataAs[types.DataTask](t, call(t, router, "POST", base+"/exports", gin.H{"resource": "customers"}, "", 202))
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() { RunDataTasks(ctx, database); close(finished) }()
	defer func() { cancel(); <-finished }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var task types.DataTask
		database.First(&task, last.ID)
		if task.Status == "completed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background task did not complete")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTimeBucketsAndMoney(t *testing.T) {
	loc, e := time.LoadLocation("Asia/Shanghai")
	if e != nil {
		t.Fatal(e)
	}
	sunday := time.Date(2026, 11, 29, 18, 0, 0, 0, loc)
	if bucket(sunday, "week", loc).Weekday() != time.Monday {
		t.Fatal("week should begin on Monday")
	}
	if _, e = amount(1<<62, 4); e == nil {
		t.Fatal("money multiplication overflow must be rejected")
	}
	if canTransition(types.Completed, types.Canceled) {
		t.Fatal("completed order cannot be canceled")
	}
	if !canTransition(types.Canceled, types.Canceled) {
		t.Fatal("cancel retries must be idempotent")
	}
}
