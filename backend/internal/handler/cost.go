package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) InventoryCost(c *gin.Context) {
	id, err := paramID(c, "product_id")
	if err != nil {
		fail(c, err)
		return
	}
	v, err := h.service.InventoryCost(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, v, err)
}
func (h *Handler) CostBatches(c *gin.Context) {
	id, err := paramID(c, "product_id")
	if err != nil {
		fail(c, err)
		return
	}
	v, err := h.service.CostBatches(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, v, err)
}
func (h *Handler) OrderCost(c *gin.Context) {
	id, err := paramID(c, "order_id")
	if err != nil {
		fail(c, err)
		return
	}
	v, err := h.service.OrderCost(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, v, err)
}
func (h *Handler) AdjustmentCostAllocations(c *gin.Context) {
	id, err := paramID(c, "adjustment_id")
	if err != nil {
		fail(c, err)
		return
	}
	v, err := h.service.AdjustmentCostAllocations(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, v, err)
}
