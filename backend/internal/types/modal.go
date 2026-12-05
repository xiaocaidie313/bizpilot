package types

import (
	"gorm.io/gorm"
	"time"
)

const TestOwnerUsername = "bizpilot-test"

// 商家账号----当前阶段固定使用测试账号
type Owner struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Username  string    `gorm:"unique" json:"username"`
	Email     *string   `gorm:"unique" json:"email"`
	Password  string    `json:"-"`
	Shops     []Shop    `gorm:"many2many:owner_shops;" json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type ShopType string

const (
	FoodShop     ShopType = "food"
	ClothingShop ShopType = "clothing"
)

// 店铺----业务数据都按店铺隔离
type Shop struct {
	IsDemo      bool      `gorm:"not null;default:false" json:"is_demo"`
	ID          uint      `gorm:"primaryKey" json:"id"`
	Type        ShopType  `json:"type"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// 商品----金额统一用分 删除后保留历史关联
type Product struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	ShopID      uint           `gorm:"index;not null" json:"shop_id"`
	Shop        Shop           `gorm:"foreignKey:ShopID" json:"-"`
	Title       string         `gorm:"not null" json:"title"`
	Description string         `json:"description"`
	Price       int64          `json:"price"`
	Stock       int            `json:"stock"`
	HasVariants bool           `gorm:"not null;default:false" json:"has_variants"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

// 顾客资料----支持还没有成交的本店客户
type Customer struct {
	Age            *int           `json:"age"`
	Gender         string         `json:"gender"`
	Identity       string         `json:"identity"`
	PreferenceTags []string       `gorm:"serializer:json" json:"preference_tags"`
	ID             uint           `gorm:"primaryKey" json:"id"`
	ShopID         uint           `gorm:"index;uniqueIndex:customer_shop_email;uniqueIndex:customer_shop_phone" json:"shop_id"`
	Name           string         `gorm:"not null" json:"name"`
	Email          *string        `gorm:"uniqueIndex:customer_shop_email" json:"email"`
	Phone          *string        `gorm:"uniqueIndex:customer_shop_phone" json:"phone"`
	Address        string         `json:"address"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"`
}
type OrderStatus string

const (
	Pending        OrderStatus = "pending"
	Processing     OrderStatus = "processing"
	Shipped        OrderStatus = "shipped"
	Delivered      OrderStatus = "delivered"
	Canceled       OrderStatus = "canceled"
	WaitingPayment OrderStatus = "waiting_payment"
	Returned       OrderStatus = "returned"
	RefundOnly     OrderStatus = "refund_only"
	WaitingReturn  OrderStatus = "waiting_return"
	Refunded       OrderStatus = "refunded"
	Completed      OrderStatus = "completed"
	Failed         OrderStatus = "failed"
)

// 订单----创建时扣库存 完成时记录成交时间
type Order struct {
	ID          uint        `gorm:"primaryKey" json:"id"`
	CustomerID  uint        `gorm:"index;not null" json:"customer_id"`
	Customer    Customer    `gorm:"foreignKey:CustomerID" json:"-"`
	ShopID      uint        `gorm:"index;not null" json:"shop_id"`
	Shop        Shop        `gorm:"foreignKey:ShopID" json:"-"`
	Items       []OrderItem `gorm:"foreignKey:OrderID" json:"items"`
	Status      OrderStatus `gorm:"not null" json:"status"`
	TotalPrice  int64       `gorm:"not null" json:"total_price"`
	CompletedAt *time.Time  `gorm:"index" json:"completed_at"`
	Source      string      `json:"source"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

// 订单明细----保存成交时的名称和价格
type OrderItem struct {
	CostSnapshot *OrderItemCost `gorm:"foreignKey:OrderItemID;constraint:OnDelete:CASCADE" json:"cost_snapshot"`
	ID           uint           `gorm:"primaryKey" json:"id"`
	OrderID      uint           `gorm:"index;not null" json:"order_id"`
	ProductID    uint           `gorm:"index;not null" json:"product_id"`
	SKUID        *uint          `gorm:"column:sku_id;index" json:"sku_id"`
	SKU          *ProductSKU    `gorm:"foreignKey:SKUID" json:"-"`
	Color        string         `json:"color"`
	Size         string         `json:"size"`
	Product      Product        `gorm:"foreignKey:ProductID" json:"-"`
	ProductTitle string         `gorm:"not null" json:"product_title"`
	Quantity     int            `gorm:"not null" json:"quantity"`
	UnitPrice    int64          `gorm:"not null" json:"unit_price"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

// 库存流水----补货 盘点 损耗 订单扣减和回补都记录
type InventoryAdjustment struct {
	CostTracked         bool        `gorm:"not null;default:false" json:"cost_tracked"`
	KnownCostAmount     int64       `json:"known_cost_amount"`
	UnknownCostQuantity int         `json:"unknown_cost_quantity"`
	CostAmount          *int64      `json:"cost_amount"`
	ID                  uint        `gorm:"primaryKey" json:"id"`
	ShopID              uint        `gorm:"index" json:"shop_id"`
	ProductID           uint        `gorm:"index" json:"product_id"`
	SKUID               *uint       `gorm:"column:sku_id;index" json:"sku_id"`
	SKU                 *ProductSKU `gorm:"foreignKey:SKUID" json:"-"`
	SKUStockAfter       *int        `json:"sku_stock_after"`
	QuantityDelta       int         `json:"quantity_delta"`
	StockAfter          int         `json:"stock_after"`
	Reason              string      `json:"reason"`
	Note                string      `json:"note"`
	Source              string      `json:"source"`
	SourceID            uint        `json:"source_id"`
	CreatedAt           time.Time   `gorm:"index" json:"created_at"`
}

// 订单评价----每单一条 评分 1 到 5 差评为 1 到 2
type Review struct {
	ID         uint           `gorm:"primaryKey" json:"id"`
	ShopID     uint           `gorm:"index" json:"shop_id"`
	OrderID    uint           `gorm:"uniqueIndex;not null" json:"order_id"`
	CustomerID uint           `gorm:"index;not null" json:"customer_id"`
	Order      Order          `gorm:"foreignKey:OrderID" json:"-"`
	Customer   Customer       `gorm:"foreignKey:CustomerID" json:"-"`
	Rating     int            `gorm:"not null" json:"rating"`
	Comment    string         `gorm:"not null" json:"comment"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"index" json:"-"`
}

// 退款记录----登记已完成的业务退款 暂不调用支付渠道
type Refund struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ShopID     uint      `gorm:"index" json:"shop_id"`
	OrderID    uint      `gorm:"index" json:"order_id"`
	Amount     int64     `json:"amount"`
	Status     string    `json:"status"`
	Reason     string    `json:"reason"`
	Restock    bool      `json:"restock"`
	RefundedAt time.Time `json:"refunded_at"`
	CreatedAt  time.Time `json:"created_at"`
}

// 幂等记录----同一店铺 同一路径 同一个键只执行一次
type IdempotencyRecord struct {
	ID          uint   `gorm:"primaryKey"`
	Scope       string `gorm:"size:255;uniqueIndex:idempotency_scope_key"`
	Key         string `gorm:"size:128;uniqueIndex:idempotency_scope_key"`
	RequestHash string
	Status      int
	Response    []byte
	Location    string
	CreatedAt   time.Time
}

// 数据任务----文件存数据库 当前版本使用单进程后台任务
type DataTask struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	ShopID       uint       `gorm:"index" json:"shop_id"`
	Kind         string     `gorm:"index" json:"kind"`
	Resource     string     `json:"resource"`
	Status       string     `gorm:"index" json:"status"`
	TotalRows    int        `json:"total_rows"`
	SuccessCount int        `json:"success_count"`
	FailureCount int        `json:"failure_count"`
	Message      string     `json:"message"`
	Payload      []byte     `json:"-"`
	Filters      string     `json:"-"`
	Result       []byte     `json:"-"`
	GeneratedAt  *time.Time `json:"generated_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}
type ImportError struct {
	ID      uint   `gorm:"primaryKey" json:"-"`
	TaskID  uint   `gorm:"uniqueIndex:import_error_line" json:"-"`
	Line    int    `gorm:"uniqueIndex:import_error_line" json:"line"`
	Message string `json:"message"`
}

// 导入去重----external_id 在店铺和资源内唯一
type ImportReceipt struct {
	ID         uint   `gorm:"primaryKey"`
	ShopID     uint   `gorm:"uniqueIndex:import_external"`
	Resource   string `gorm:"size:32;uniqueIndex:import_external"`
	ExternalID string `gorm:"size:128;uniqueIndex:import_external"`
	Hash       string
	ResourceID uint
	CreatedAt  time.Time
}
