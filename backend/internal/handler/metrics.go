package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) MetricDefinitions(c *gin.Context) {
	result, err := h.service.MetricDefinitions(c.Request.Context())
	send(c, result, err)
}
func (h *Handler) ProductMetrics(c *gin.Context) {
	result, err := h.service.ProductMetrics(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}
func (h *Handler) CreateDemoShop(c *gin.Context) {
	writeBody(c, 201, func(in types.DemoShopInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateDemoShop(c.Request.Context(), in, m)
	})
}
