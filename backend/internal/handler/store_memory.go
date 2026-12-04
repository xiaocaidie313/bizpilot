package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListStoreMemories(c *gin.Context) {
	v, e := h.service.ListStoreMemories(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, v, e)
}
func (h *Handler) CreateStoreMemory(c *gin.Context) {
	writeBody(c, 201, func(in types.StoreMemoryInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateStoreMemory(c.Request.Context(), shopID(c), in, m)
	})
}
func (h *Handler) GetStoreMemory(c *gin.Context) {
	id, e := paramID(c, "memory_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetStoreMemory(c.Request.Context(), shopID(c), id)
	send(c, v, e)
}
func (h *Handler) PatchStoreMemory(c *gin.Context) {
	id, e := paramID(c, "memory_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody(c, 200, func(in types.StoreMemoryPatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchStoreMemory(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) DeleteStoreMemory(c *gin.Context) {
	id, e := paramID(c, "memory_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.DeleteStoreMemory(c.Request.Context(), shopID(c), id)
	send(c, v, e)
}
