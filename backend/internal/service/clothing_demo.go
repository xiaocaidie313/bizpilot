package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"fmt"
	"time"
)

func (s *Service) CreateDemoShop(ctx context.Context, in types.DemoShopInput, m types.Mutation) (types.MutationResult, error) {
	if in.Seed < 0 || in.Seed > 1000000000 {
		return types.MutationResult{}, bad("seed支持0至1000000000")
	}
	// The created resource is a shop; its Location must point to a real shop GET.
	m.Path = "/api/v1/shops"
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		now := time.Now()
		shop := types.Shop{Name: fmt.Sprintf("服装演示店 · 场景%d", in.Seed), Type: types.ClothingShop, IsDemo: true, Description: "独立服装演示数据：增长、规格缺货、近期少销库存；不代表真实经营。"}
		if err := tx.CreateShop(&shop); err != nil {
			return nil, err
		}
		cash, reserve, budget := int64(1500000), int64(500000), int64(200000)
		risk := "cautious"
		profile := types.StoreProfile{ShopID: shop.ID, Version: 1, UpdatedAt: &now, StoreProfileFields: types.StoreProfileFields{TargetCustomer: "附近25至35岁上班族，日常通勤与休闲穿搭", MainCategories: "衬衫、工装裤、针织开衫", StylePositioning: "简约通勤、复古休闲", OperatingGoal: "控制试销投入，关注增长款与少销库存", AvailableCash: &cash, MinimumCashReserve: &reserve, MaxTrialBudget: &budget, RiskPreference: &risk}}
		if err := tx.SaveStoreProfile(&profile); err != nil {
			return nil, err
		}
		customers := []types.Customer{}
		for i := 0; i < 3; i++ {
			customer, err := insertCustomer(tx, shop.ID, types.CustomerInput{Name: fmt.Sprintf("演示顾客%d", i+1)})
			if err != nil {
				return nil, err
			}
			customers = append(customers, *customer)
		}
		titles := []string{"基础通勤衬衫", "复古工装裤", "秋季针织开衫"}
		prices := []int64{15900, 19900, 13900}
		products := []types.Product{}
		allSKUs := [][]types.ProductSKU{}
		for i, title := range titles {
			stock := 100
			input := types.ProductInput{Title: title, Description: "服装演示场景商品", Price: &prices[i], HasVariants: true}
			for _, color := range []string{"黑色", "白色"} {
				for _, size := range []string{"M", "L"} {
					n := stock
					input.SKUs = append(input.SKUs, types.SKUInput{Color: color, Size: size, Stock: &n})
				}
			}
			p, err := insertProduct(tx, shop.ID, input)
			if err != nil {
				return nil, err
			}
			products = append(products, *p)
			skus, err := tx.ListSKUs(shop.ID, p.ID)
			if err != nil {
				return nil, err
			}
			allSKUs = append(allSKUs, skus)
		}
		count := 0
		for age := 27; age >= 0; age-- {
			for i, p := range products {
				qty := 1
				if i == 0 && age < 7 {
					qty = 3
				}
				if i == 1 && age < 7 {
					qty = 4
				} else if i == 1 && age < 14 {
					qty = 2
				}
				if i == 2 && age%7 != 0 {
					continue
				}
				if i == 2 && age < 7 && age != 0 {
					continue
				}
				index := (age + int(in.Seed%4)) % 4
				sku := allSKUs[i][index]
				order, err := placeOrder(tx, shop.ID, types.OrderInput{CustomerID: customers[age%3].ID, Status: types.Completed, Items: []types.OrderLine{{ProductID: p.ID, SKUID: &sku.ID, Quantity: qty}}})
				if err != nil {
					return nil, err
				}
				at := now.Add(-time.Duration(age)*24*time.Hour - time.Hour)
				if err = tx.DateDemoOrder(shop.ID, order.ID, at); err != nil {
					return nil, err
				}
				count++
			}
		}
		// A recorded stocktake creates an explicit observed stockout; no latent
		// unfulfilled-demand truth is exposed to the assistant.
		sku, err := tx.GetSKU(shop.ID, products[0].ID, allSKUs[0][0].ID, true)
		if err != nil {
			return nil, err
		}
		if sku.Stock > 0 {
			if _, err = adjustStockSKU(tx, shop.ID, products[0].ID, &sku.ID, -sku.Stock, "stocktake", "demo_scenario", 0, "演示场景盘点：一个已建档尺码缺货", false); err != nil {
				return nil, err
			}
		}
		return types.DemoShopResult{Shop: shop, Scenario: "clothing-v1", Seed: in.Seed, ProductCount: 3, CustomerCount: 3, OrderCount: count}, nil
	})
}
