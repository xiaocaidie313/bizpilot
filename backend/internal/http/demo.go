package http

import (
	"bizpilot/internal/types"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// 演示数据----只写入固定测试店铺 重复执行不会再生成一份
func SeedDemo(database *gorm.DB) error {
	return database.Transaction(func(tx *gorm.DB) error {
		var shop types.Shop
		if e := tx.Where("id IN (SELECT shop_id FROM owner_shops WHERE owner_id IN (SELECT id FROM owners WHERE username = ?))", types.TestOwnerUsername).Order("id").First(&shop).Error; e != nil {
			return e
		}
		marker := types.ImportReceipt{ShopID: shop.ID, Resource: "demo", ExternalID: "v1", Hash: "demo-v1"}
		r := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&marker)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 0 {
			return nil
		}
		products := []*types.Product{}
		for _, item := range []struct {
			title string
			price int64
			stock int
		}{{"美式咖啡", 1800, 30}, {"拿铁", 2500, 8}, {"曲奇", 1200, 0}} {
			p, e := insertProduct(tx, shop.ID, productInput{Title: item.title, Price: &item.price, Stock: &item.stock})
			if e != nil {
				return e
			}
			products = append(products, p)
		}
		customers := []*types.Customer{}
		for _, name := range []string{"演示客户小李", "演示客户小王"} {
			v, e := insertCustomer(tx, shop.ID, customerInput{Name: name})
			if e != nil {
				return e
			}
			customers = append(customers, v)
		}
		for i := 0; i < 7; i++ {
			p := products[i%len(products)]
			raw, _ := json.Marshal([]historicalLine{{ProductID: p.ID, ProductTitle: p.Title, Quantity: i%3 + 1, UnitPrice: p.Price}})
			_, e := importHistoricalOrder(tx, shop.ID, map[string]string{"customer_id": formattedID(customers[i%2].ID), "status": "completed", "completed_at": time.Now().AddDate(0, 0, -i).Add(-time.Hour).Format(time.RFC3339), "items_json": string(raw)})
			if e != nil {
				return fmt.Errorf("准备演示订单失败: %w", e)
			}
		}
		return nil
	})
}
