package http

import (
	dbpkg "bizpilot/internal/db"
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func inventorySignalFixture(t *testing.T) (*gorm.DB, *gin.Engine, types.Shop, types.Shop) {
	t.Helper()
	dsn := os.Getenv("BIZPILOT_TEST_DSN")
	if dsn == "" {
		t.Skip("set BIZPILOT_TEST_DSN to an isolated PostgreSQL database")
	}
	database, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	var name string
	if err = database.Raw("SELECT current_database()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "bizpilot_rest_test_") {
		t.Fatal("requires an isolated PostgreSQL test database")
	}
	tx := database.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	t.Cleanup(func() { tx.Rollback() })
	if err = dbpkg.AutoMigrate(tx); err != nil {
		t.Fatal(err)
	}
	if err = dbpkg.Seed(tx); err != nil {
		t.Fatal(err)
	}
	var owner types.Owner
	if err = tx.Where("username = ?", types.TestOwnerUsername).First(&owner).Error; err != nil {
		t.Fatal(err)
	}
	shop, foreign := types.Shop{Name: "库存信号测试", Type: types.ClothingShop}, types.Shop{Name: "其他店铺", Type: types.ClothingShop}
	if err = tx.Create(&shop).Error; err != nil {
		t.Fatal(err)
	}
	if err = tx.Create(&foreign).Error; err != nil {
		t.Fatal(err)
	}
	if err = tx.Model(&owner).Association("Shops").Append(&shop); err != nil {
		t.Fatal(err)
	}
	return tx, SetupRouter(tx), shop, foreign
}

func TestInventorySignalsContract(t *testing.T) {
	tx, router, shop, foreign := inventorySignalFixture(t)
	var products []types.Product
	for i, stock := range []int{0, 1, 10, 11, 0} {
		p := types.Product{ShopID: shop.ID, Title: fmt.Sprintf("测试服装%d", i), Stock: stock, Price: 12900}
		if err := tx.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		products = append(products, p)
	}
	if err := tx.Delete(&products[4]).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&types.Product{ShopID: foreign.ID, Title: "其他商家不可见", Stock: 0, Price: 9900}).Error; err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("/api/v1/shops/%d/insights/inventory", shop.ID)
	response := call(t, router, "GET", base, nil, "", 200)
	var envelope struct {
		Data       []types.InventorySignal `json:"data"`
		Pagination types.Pagination        `json:"pagination"`
		Meta       types.Map               `json:"meta"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Data) != 3 || envelope.Pagination.Total != 3 || envelope.Data[0].Kind != types.OutOfStockSignal || envelope.Data[1].Kind != types.LowStockSignal || envelope.Data[2].Stock != 10 {
		t.Fatalf("wrong signal boundary: %s", response.Body.String())
	}
	if envelope.Data[0].ObservedAt.IsZero() || envelope.Meta["rule_version"] != types.InventorySignalRuleVersion {
		t.Fatal("missing observation or rule metadata")
	}
	page := dataAs[[]types.InventorySignal](t, call(t, router, "GET", base+"?page=2&page_size=1", nil, "", 200))
	if len(page) != 1 || page[0].ProductID != products[1].ID {
		t.Fatal("pagination or order differs")
	}
	zero := dataAs[[]types.InventorySignal](t, call(t, router, "GET", base+"?stock_lte=0", nil, "", 200))
	if len(zero) != 1 || zero[0].Stock != 0 {
		t.Fatal("zero threshold should retain only out-of-stock products")
	}
	low := dataAs[[]types.InventorySignal](t, call(t, router, "GET", base+"?kind=low_stock&stock_lte=1", nil, "", 200))
	if len(low) != 1 || low[0].Stock != 1 {
		t.Fatal("low stock includes zero or exceeds threshold")
	}
	empty := call(t, router, "GET", base+"?kind=low_stock&stock_lte=0", nil, "", 200)
	if !strings.Contains(empty.Body.String(), `"data":[]`) {
		t.Fatal("empty list must be an array")
	}
	for _, query := range []string{"kind=forecast", "stock_lte=-1", "stock_lte=1000000001", "stock_lte=1&stock_lte=2", "page_size=101", "unknown=1"} {
		call(t, router, "GET", base+"?"+query, nil, "", 400)
	}
	call(t, router, "GET", fmt.Sprintf("/api/v1/shops/%d/insights/inventory", foreign.ID), nil, "", 404)
	if err := tx.Model(&products[1]).Update("stock", 20).Error; err != nil {
		t.Fatal(err)
	}
	after := dataAs[[]types.InventorySignal](t, call(t, router, "GET", base, nil, "", 200))
	if len(after) != 2 {
		t.Fatal("signal did not reflect current inventory after stock change")
	}
	for _, signal := range after {
		if signal.ProductID == products[1].ID || strings.Contains(signal.ProductTitle, "不可见") {
			t.Fatal("stale or foreign inventory leaked")
		}
	}
}
