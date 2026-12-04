package db

import (
	"fmt"
	"net"
	"net/url"
	"time"

	"bizpilot/internal/config"
	"bizpilot/internal/types"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// 连接数据库----配置错误由数据库驱动返回
func NewDB(cfg config.DatabaseConfig) (*gorm.DB, error) {
	driver, err := dbDriver(cfg)
	if err != nil {
		return nil, err
	}
	return gorm.Open(driver, &gorm.Config{})
}

// 数据库驱动----连接串和驱动在这里一起选择
func dbDriver(cfg config.DatabaseConfig) (gorm.Dialector, error) {
	address := net.JoinHostPort(cfg.Host, cfg.Port)
	switch cfg.Driver {
	case config.DatabaseDriverPostgres:
		// 使用 URL 编码----密码可以包含空格和特殊字符
		dsn := url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(cfg.Username, cfg.Password),
			Host:   address,
			Path:   "/" + cfg.Database,
		}
		query := url.Values{}
		query.Set("sslmode", cfg.SSLMode)
		query.Set("connect_timeout", "5")
		dsn.RawQuery = query.Encode()
		return postgres.Open(dsn.String()), nil
	case config.DatabaseDriverMySQL:
		dsn := mysqldriver.NewConfig()
		dsn.User = cfg.Username
		dsn.Passwd = cfg.Password
		dsn.Net = "tcp"
		dsn.Addr = address
		dsn.DBName = cfg.Database
		dsn.ParseTime = true
		dsn.Loc = time.UTC
		dsn.Timeout = 5 * time.Second
		dsn.Params = map[string]string{"charset": "utf8mb4"}
		return mysql.Open(dsn.FormatDSN()), nil
	default:
		return nil, fmt.Errorf("不支持的数据库类型: %s", cfg.Driver)
	}
}

// 自动建表----购买历史和偏好使用查询结果，不重复建表
func AutoMigrate(database *gorm.DB) error {
	if err := database.AutoMigrate(
		&types.Owner{},
		&types.Shop{},
		&types.StoreProfile{},
		&types.StoreMemory{},
		&types.Product{},
		&types.ProductSKU{},
		&types.PurchaseOrder{},
		&types.PurchaseItem{},
		&types.PurchaseReceipt{},
		&types.RadarSource{}, &types.RadarCollection{}, &types.RadarHotspot{}, &types.RadarSnapshot{},
		&types.RadarTopic{},
		&types.RadarObservation{},
		&types.Opportunity{},
		&types.OpportunityEvidence{},
		&types.Conversation{},
		&types.AgentRun{},
		&types.ConversationMessage{},
		&types.AgentToolCall{},
		&types.ConversationSummary{},
		&types.DecisionRecord{},
		&types.DecisionRevision{},
		&types.DecisionFeedback{},
		&types.BusinessTask{},
		&types.BusinessPlan{},
		&types.BusinessAction{},
		&types.BusinessApproval{},
		&types.BusinessExecution{},
		&types.BusinessScenario{},
		&types.BusinessObservation{},
		&types.Customer{},
		&types.Order{},
		&types.OrderItem{},
		&types.Review{},
		&types.InventoryAdjustment{},
		&types.StockCostAccount{},
		&types.StockCostBatch{},
		&types.StockCostAllocation{},
		&types.OrderItemCost{},
		&types.Refund{},
		&types.IdempotencyRecord{},
		&types.DataTask{},
		&types.ImportError{},
		&types.ImportReceipt{},
	); err != nil {
		return fmt.Errorf("自动建表失败: %w", err)
	}
	return nil
}
