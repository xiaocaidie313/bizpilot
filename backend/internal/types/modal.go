package types

import (
	"time"

	"gorm.io/gorm"
)

// 商家账号----一个账号可以管理多家店 同一家店也可以有多个管理账号
type Owner struct {
	ID        uint    `gorm:"primaryKey"`
	Username  string  `gorm:"unique"`
	Email     *string `gorm:"unique"` // 不填时用 nil
	Password  string  `json:"-"`      // 存密码哈希----接口不返回
	Shops     []Shop  `gorm:"many2many:owner_shops;"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// 店家类型
type ShopType string

const (
	FoodShop     ShopType = "food"
	ClothingShop ShopType = "clothing"
)

// 店家
type Shop struct {
	ID          uint `gorm:"primaryKey"`
	Type        ShopType
	Name        string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// 商品
type Product struct {
	ID          uint   `gorm:"primaryKey"`
	ShopID      uint   `gorm:"index;not null"`
	Shop        Shop   `gorm:"foreignKey:ShopID"`
	Title       string `gorm:"not null"`
	Description string
	Price       int64 // 商品价格----单位分
	Stock       int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// 顾客资料----登录认证后续接入
type Customer struct {
	ID        uint    `gorm:"primaryKey"`
	Name      string  `gorm:"not null"`
	Email     *string `gorm:"unique"` // 邮箱和手机号可不填----用 nil 表示
	Phone     *string `gorm:"unique"`
	Address   string
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

// 订单状态
type OrderStatus string

const (
	Pending        OrderStatus = "pending"         // 待处理
	Processing     OrderStatus = "processing"      // 处理中
	Shipped        OrderStatus = "shipped"         // 已发货
	Delivered      OrderStatus = "delivered"       // 已送达
	Canceled       OrderStatus = "canceled"        // 已取消
	WaitingPayment OrderStatus = "waiting_payment" // 等待付款
	Returned       OrderStatus = "returned"        // 退货
	RefundOnly     OrderStatus = "refund_only"     // 仅退款
	WaitingReturn  OrderStatus = "waiting_return"  // 等待退货
	Refunded       OrderStatus = "refunded"        // 退款且退货
	Completed      OrderStatus = "completed"       // 完成----付款成功 且 顾客确认收货
	Failed         OrderStatus = "failed"          // 失败
)

// 订单
type Order struct {
	ID         uint        `gorm:"primaryKey"`
	CustomerID uint        `gorm:"index;not null"`
	Customer   Customer    `gorm:"foreignKey:CustomerID"`
	ShopID     uint        `gorm:"index;not null"`
	Shop       Shop        `gorm:"foreignKey:ShopID"`
	Items      []OrderItem `gorm:"foreignKey:OrderID"`
	Status     OrderStatus `gorm:"not null"`
	TotalPrice int64       `gorm:"not null"` // 实付总金额----单位分
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// 订单明细----记录买了什么 买了多少 当时多少钱
// 购买历史从这里查----商品后面改名或调价 不影响已经成交的记录
type OrderItem struct {
	ID           uint    `gorm:"primaryKey"`
	OrderID      uint    `gorm:"index;not null"`
	ProductID    uint    `gorm:"index;not null"`
	Product      Product `gorm:"foreignKey:ProductID"`
	ProductTitle string  `gorm:"not null"` // 下单时的商品名称
	Quantity     int     `gorm:"not null"`
	UnitPrice    int64   `gorm:"not null"` // 成交单价----单位分 下单时保存
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// @ 是否要区分 电商和线下 ？

// 订单评价
type Review struct {
	ID         uint     `gorm:"primaryKey"`
	OrderID    uint     `gorm:"index;not null"`
	CustomerID uint     `gorm:"index;not null"`
	Order      Order    `gorm:"foreignKey:OrderID"`
	Customer   Customer `gorm:"foreignKey:CustomerID"`
	Rating     int      `gorm:"not null"`
	Comment    string   `gorm:"not null"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
	DeletedAt  gorm.DeletedAt `gorm:"index"`
}
