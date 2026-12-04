package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListRadarTopics(c *gin.Context) {
	v, e := h.service.ListRadarTopics(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, v, e)
}
func (h *Handler) CreateRadarTopic(c *gin.Context) {
	writeBody(c, 201, func(in types.RadarTopicInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateRadarTopic(c.Request.Context(), shopID(c), in, m)
	})
}
func (h *Handler) GetRadarTopic(c *gin.Context) {
	id, e := paramID(c, "topic_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetRadarTopic(c.Request.Context(), shopID(c), id)
	send(c, v, e)
}
func (h *Handler) AddRadarObservation(c *gin.Context) {
	id, e := paramID(c, "topic_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody(c, 201, func(in types.RadarObservationInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.AddRadarObservation(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) GetRadarObservation(c *gin.Context) {
	topic, e := paramID(c, "topic_id")
	if e != nil {
		fail(c, e)
		return
	}
	id, e := paramID(c, "observation_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetRadarObservation(c.Request.Context(), shopID(c), topic, id)
	send(c, v, e)
}
func (h *Handler) ListOpportunities(c *gin.Context) {
	v, e := h.service.ListOpportunities(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, v, e)
}
func (h *Handler) ScanRadar(c *gin.Context) {
	writeBody(c, 200, func(_ types.PurchaseReceiptInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.ScanRadar(c.Request.Context(), shopID(c), m)
	})
}
func (h *Handler) GetOpportunity(c *gin.Context) {
	id, e := paramID(c, "opportunity_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetOpportunity(c.Request.Context(), shopID(c), id)
	send(c, v, e)
}
func (h *Handler) PatchOpportunity(c *gin.Context) {
	id, e := paramID(c, "opportunity_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody(c, 200, func(in types.OpportunityPatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchOpportunity(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) AddOpportunityEvidence(c *gin.Context) {
	id, e := paramID(c, "opportunity_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody(c, 201, func(in types.OpportunityEvidenceInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.AddOpportunityEvidence(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) GetOpportunityEvidence(c *gin.Context) {
	id, e := paramID(c, "opportunity_id")
	if e != nil {
		fail(c, e)
		return
	}
	eid, e := paramID(c, "evidence_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetOpportunityEvidence(c.Request.Context(), shopID(c), id, eid)
	send(c, v, e)
}
func (h *Handler) OpportunityToTask(c *gin.Context) {
	id, e := paramID(c, "opportunity_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody(c, 201, func(in types.BusinessTaskInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.OpportunityToTask(c.Request.Context(), shopID(c), id, in, m)
	})
}
