package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListDecisions(c *gin.Context) {
	v, e := h.service.ListDecisions(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, v, e)
}
func (h *Handler) CreateDecision(c *gin.Context) {
	writeBody(c, 201, func(in types.DecisionInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateDecision(c.Request.Context(), shopID(c), in, m)
	})
}
func (h *Handler) GetDecision(c *gin.Context) {
	id, e := paramID(c, "decision_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetDecision(c.Request.Context(), shopID(c), id)
	send(c, v, e)
}
func (h *Handler) PatchDecision(c *gin.Context) {
	id, e := paramID(c, "decision_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody(c, 200, func(in types.DecisionPatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchDecision(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) EvaluateDecision(c *gin.Context) {
	id, e := paramID(c, "decision_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody(c, 200, func(in types.DecisionEvaluationInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.EvaluateDecision(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) GetDecisionFeedback(c *gin.Context) {
	decision, e := paramID(c, "decision_id")
	if e != nil {
		fail(c, e)
		return
	}
	id, e := paramID(c, "feedback_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetDecisionFeedback(c.Request.Context(), shopID(c), decision, id)
	send(c, v, e)
}
func (h *Handler) GetDecisionRevision(c *gin.Context) {
	decision, e := paramID(c, "decision_id")
	if e != nil {
		fail(c, e)
		return
	}
	id, e := paramID(c, "revision_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetDecisionRevision(c.Request.Context(), shopID(c), decision, id)
	send(c, v, e)
}
