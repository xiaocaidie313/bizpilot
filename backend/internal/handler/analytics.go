package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) Overview(c *gin.Context) {
	result, err := h.service.Overview(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) SalesTrend(c *gin.Context) {
	result, err := h.service.SalesTrend(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) ProductRankings(c *gin.Context) {
	result, err := h.service.ProductRankings(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) CustomerSummary(c *gin.Context) {
	result, err := h.service.CustomerSummary(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) CustomerRankings(c *gin.Context) {
	result, err := h.service.CustomerRankings(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) InventorySummary(c *gin.Context) {
	result, err := h.service.InventorySummary(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) ReviewSummary(c *gin.Context) {
	result, err := h.service.ReviewSummary(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) PurchaseSummary(c *gin.Context) {
	id, e := paramID(c, "customer_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.PurchaseSummary(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) ProductPreferences(c *gin.Context) {
	id, e := paramID(c, "customer_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.ProductPreferences(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, result, err)
}
