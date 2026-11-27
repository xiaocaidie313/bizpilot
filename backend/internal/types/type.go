package types

import "time"

// 购买历史----订单和订单明细的查询结果 不单独建表
type BuyHistory struct {
	OrderID      uint
	CustomerID   uint
	ShopID       uint
	ProductID    uint
	ProductTitle string
	Quantity     int
	UnitPrice    int64 // 成交单价----单位分
	CreatedAt    time.Time
}

// 购买统计----同一个顾客在同一家店购买同一商品的统计结果
type BuyRecord struct {
	ProductID    uint
	ProductTitle string
	Count        int64 // 购买次数----按不同订单计数
	Quantity     int64 // 累计购买数量
	TotalPrice   int64 // 商品明细金额合计----单位分 不含订单级优惠分摊
}

// 购买偏好----目前只考虑固定一个商家 后续按已完成订单统计
type BuyPreferences struct {
	CustomerID uint
	ShopID     uint
	Records    []BuyRecord
}
