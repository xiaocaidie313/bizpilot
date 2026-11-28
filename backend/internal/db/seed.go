package db

import (
	"bizpilot/internal/types"
	"gorm.io/gorm"
)

// 测试身份和店铺----重复启动只补缺失数据
func Seed(database *gorm.DB) error {
	return database.Transaction(func(tx *gorm.DB) error {
		var owner types.Owner
		if err := tx.Where("username = ?", types.TestOwnerUsername).FirstOrCreate(&owner, types.Owner{Username: types.TestOwnerUsername}).Error; err != nil {
			return err
		}
		var shop types.Shop
		if err := tx.Joins("JOIN owner_shops ON owner_shops.shop_id = shops.id").Where("owner_shops.owner_id = ?", owner.ID).Order("shops.id").First(&shop).Error; err == nil {
			return nil
		} else if err != gorm.ErrRecordNotFound {
			return err
		}
		shop = types.Shop{Name: "BizPilot 测试店铺", Type: types.FoodShop, Description: "Agent 接入前接口联调用"}
		if err := tx.Create(&shop).Error; err != nil {
			return err
		}
		return tx.Model(&owner).Association("Shops").Append(&shop)
	})
}
