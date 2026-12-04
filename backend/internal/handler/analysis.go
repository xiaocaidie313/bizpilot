package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ProfitAnalysis(c *gin.Context) {
	v, e := h.service.ProfitAnalysis(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, v, e)
}
func (h *Handler) ReturnAnalysis(c *gin.Context) {
	v, e := h.service.ReturnAnalysis(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, v, e)
}
func (h *Handler) PeriodComparison(c *gin.Context) {
	v, e := h.service.PeriodComparison(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, v, e)
}
