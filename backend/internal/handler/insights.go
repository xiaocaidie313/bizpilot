package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) InventorySignals(c *gin.Context) {
	result, err := h.service.InventorySignals(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) CustomerProfile(c *gin.Context) {
	result, err := h.service.CustomerProfile(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}
