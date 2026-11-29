package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) Register(router *gin.Engine) {
	router.Use(requestContext)

	// 健康检查----这里只检查 HTTP 服务是否存活
	router.GET("/api/v1/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "OK"})
	})
	router.NoRoute(func(c *gin.Context) { fail(c, types.Missing()) })
	router.NoMethod(func(c *gin.Context) {
		fail(c, &types.BusinessError{Status: 405, Code: "METHOD_NOT_ALLOWED", Message: "该资源不支持此方法"})
	})
	v := router.Group("/api/v1")
	v.GET("/shops", h.ListShops)
	v.POST("/shops", h.CreateShop)
	s := v.Group("/shops/:shop_id", h.ShopScope)
	s.GET("", h.GetShop)
	s.PATCH("", h.PatchShop)
	s.GET("/products", h.ListProducts)
	s.POST("/products", h.CreateProduct)
	s.GET("/products/:product_id", h.GetProduct)
	s.PATCH("/products/:product_id", h.PatchProduct)
	s.DELETE("/products/:product_id", h.DeleteProduct)
	s.GET("/customers", h.ListCustomers)
	s.POST("/customers", h.CreateCustomer)
	s.GET("/customers/:customer_id", h.GetCustomer)
	s.PATCH("/customers/:customer_id", h.PatchCustomer)
	s.DELETE("/customers/:customer_id", h.DeleteCustomer)
	s.GET("/customers/:customer_id/orders", h.CustomerOrders)
	s.GET("/customers/:customer_id/purchase-summary", h.PurchaseSummary)
	s.GET("/customers/:customer_id/product-preferences", h.ProductPreferences)
	s.GET("/orders", h.ListOrders)
	s.POST("/orders", h.CreateOrder)
	s.GET("/orders/:order_id", h.GetOrder)
	s.PATCH("/orders/:order_id", h.PatchOrder)
	s.GET("/inventory-adjustments", h.ListAdjustments)
	s.POST("/inventory-adjustments", h.CreateAdjustment)
	s.GET("/inventory-adjustments/:adjustment_id", h.GetAdjustment)
	s.POST("/orders/:order_id/reviews", h.CreateReview)
	s.GET("/reviews", h.ListReviews)
	s.GET("/reviews/:review_id", h.GetReview)
	s.PATCH("/reviews/:review_id", h.PatchReview)
	s.DELETE("/reviews/:review_id", h.DeleteReview)
	s.POST("/orders/:order_id/refunds", h.CreateRefund)
	s.GET("/orders/:order_id/refunds", h.ListRefunds)
	s.GET("/analytics/overview", h.Overview)
	s.GET("/analytics/sales-trend", h.SalesTrend)
	s.GET("/analytics/product-rankings", h.ProductRankings)
	s.GET("/analytics/customer-summary", h.CustomerSummary)
	s.GET("/analytics/customer-rankings", h.CustomerRankings)
	s.GET("/analytics/inventory-summary", h.InventorySummary)
	s.GET("/analytics/review-summary", h.ReviewSummary)
	s.POST("/imports", h.CreateImport)
	s.GET("/imports", h.ListImports)
	s.GET("/imports/:import_id", h.GetImport)
	s.GET("/imports/:import_id/errors", h.ImportErrors)
	s.POST("/exports", h.CreateExport)
	s.GET("/exports/:export_id", h.GetExport)
	s.GET("/exports/:export_id/file", h.ExportFile)

}
