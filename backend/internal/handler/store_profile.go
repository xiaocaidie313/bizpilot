package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) GetStoreProfile(c *gin.Context) {
	result, err := h.service.GetStoreProfile(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) PutStoreProfile(c *gin.Context) {
	if len(c.Request.URL.Query()) != 0 {
		fail(c, bad("画像保存不支持查询参数"))
		return
	}
	writeBody(c, 200, func(in types.StoreProfileInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.PutStoreProfile(c.Request.Context(), shopID(c), in, m)
	})
}
