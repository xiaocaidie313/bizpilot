package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) RadarProviders(c *gin.Context) {
	v, e := h.service.RadarProviders(c.Request.Context(), shopID(c))
	send(c, v, e)
}
func (h *Handler) RadarSources(c *gin.Context) {
	v, e := h.service.RadarSources(c.Request.Context(), shopID(c))
	send(c, v, e)
}
func (h *Handler) CreateRadarSource(c *gin.Context) {
	writeBody(c, 201, func(in types.RadarSourceInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateRadarSource(c.Request.Context(), shopID(c), in, m)
	})
}
func (h *Handler) PatchRadarSource(c *gin.Context) {
	id, e := paramID(c, "source_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody(c, 200, func(in types.RadarSourcePatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchRadarSource(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) CollectRadarSource(c *gin.Context) {
	id, e := paramID(c, "source_id")
	if e != nil {
		fail(c, e)
		return
	}
	var in types.PurchaseReceiptInput
	if e = bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.CollectRadarSource(c.Request.Context(), shopID(c), id, c.GetHeader("Idempotency-Key"))
	send(c, v, e)
}
func (h *Handler) RadarCollections(c *gin.Context) {
	v, e := h.service.RadarCollections(c.Request.Context(), shopID(c))
	send(c, v, e)
}
func (h *Handler) RadarHotspots(c *gin.Context) {
	v, e := h.service.RadarHotspots(c.Request.Context(), shopID(c))
	send(c, v, e)
}

func (h *Handler) PromoteRadarHotspot(c *gin.Context) {
	id, e := paramID(c, "hotspot_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody(c, 201, func(_ types.PurchaseReceiptInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.PromoteRadarHotspot(c.Request.Context(), shopID(c), id, m)
	})
}
