package http

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 路由入口----后面在这里接业务接口
func SetupRouter(db *gorm.DB) *gin.Engine {
	return SetupRouterWithContext(context.Background(), db)
}

func SetupRouterWithContext(ctx context.Context, db *gorm.DB) *gin.Engine {
	router := gin.Default()
	router.HandleMethodNotAllowed = true
	router.Use(requestContext)
	a := &API{db: db}

	// 健康检查----这里只检查 HTTP 服务是否存活
	router.GET("/api/v1/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "OK"})
	})
	router.NoRoute(func(c *gin.Context) { fail(c, missing()) })
	router.NoMethod(func(c *gin.Context) { fail(c, &apiError{405, "METHOD_NOT_ALLOWED", "该资源不支持此方法"}) })
	v := router.Group("/api/v1")
	v.GET("/shops", a.listShops)
	v.POST("/shops", a.createShop)
	s := v.Group("/shops/:shop_id", a.shopScope)
	s.GET("", a.getShop)
	s.PATCH("", a.patchShop)
	s.GET("/products", a.listProducts)
	s.POST("/products", a.createProduct)
	s.GET("/products/:product_id", a.getProduct)
	s.PATCH("/products/:product_id", a.patchProduct)
	s.DELETE("/products/:product_id", a.deleteProduct)
	s.GET("/customers", a.listCustomers)
	s.POST("/customers", a.createCustomer)
	s.GET("/customers/:customer_id", a.getCustomer)
	s.PATCH("/customers/:customer_id", a.patchCustomer)
	s.DELETE("/customers/:customer_id", a.deleteCustomer)
	s.GET("/customers/:customer_id/orders", a.customerOrders)
	s.GET("/customers/:customer_id/purchase-summary", a.purchaseSummary)
	s.GET("/customers/:customer_id/product-preferences", a.productPreferences)
	s.GET("/orders", a.listOrders)
	s.POST("/orders", a.createOrder)
	s.GET("/orders/:order_id", a.getOrder)
	s.PATCH("/orders/:order_id", a.patchOrder)
	s.GET("/inventory-adjustments", a.listAdjustments)
	s.POST("/inventory-adjustments", a.createAdjustment)
	s.GET("/inventory-adjustments/:adjustment_id", a.getAdjustment)
	s.POST("/orders/:order_id/reviews", a.createReview)
	s.GET("/reviews", a.listReviews)
	s.GET("/reviews/:review_id", a.getReview)
	s.PATCH("/reviews/:review_id", a.patchReview)
	s.DELETE("/reviews/:review_id", a.deleteReview)
	s.POST("/orders/:order_id/refunds", a.createRefund)
	s.GET("/orders/:order_id/refunds", a.listRefunds)
	s.GET("/analytics/overview", a.overview)
	s.GET("/analytics/sales-trend", a.salesTrend)
	s.GET("/analytics/product-rankings", a.productRankings)
	s.GET("/analytics/customer-summary", a.customerSummary)
	s.GET("/analytics/customer-rankings", a.customerRankings)
	s.GET("/analytics/inventory-summary", a.inventorySummary)
	s.GET("/analytics/review-summary", a.reviewSummary)
	s.POST("/imports", a.createImport)
	s.GET("/imports", a.listImports)
	s.GET("/imports/:import_id", a.getImport)
	s.GET("/imports/:import_id/errors", a.importErrors)
	s.POST("/exports", a.createExport)
	s.GET("/exports/:export_id", a.getExport)
	s.GET("/exports/:export_id/file", a.exportFile)

	return router
}
