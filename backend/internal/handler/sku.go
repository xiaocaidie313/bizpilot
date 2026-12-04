package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListProductSKUs(c *gin.Context) {
	id, err := paramID(c, "product_id")
	if err != nil {
		fail(c, err)
		return
	}
	result, err := h.service.ListProductSKUs(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, result, err)
}
func (h *Handler) CreateSKU(c *gin.Context) {
	id, err := paramID(c, "product_id")
	if err != nil {
		fail(c, err)
		return
	}
	writeBody(c, 201, func(in types.SKUInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateSKU(c.Request.Context(), shopID(c), id, in, m)
	})
}

func (h *Handler) GetProductSKU(c *gin.Context) {
	product, err := paramID(c, "product_id")
	if err != nil {
		fail(c, err)
		return
	}
	sku, err := paramID(c, "sku_id")
	if err != nil {
		fail(c, err)
		return
	}
	result, err := h.service.GetProductSKU(c.Request.Context(), shopID(c), product, sku)
	send(c, result, err)
}
