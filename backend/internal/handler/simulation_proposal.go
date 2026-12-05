package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) GetSimulationProposal(c *gin.Context) {
	id, err := paramID(c, "opportunity_id")
	if err != nil {
		fail(c, err)
		return
	}
	v, err := h.service.PreviewOpportunitySimulation(c.Request.Context(), shopID(c), id, types.SimulationAdjustment{})
	send(c, v, err)
}
func (h *Handler) PreviewSimulationProposal(c *gin.Context) {
	id, err := paramID(c, "opportunity_id")
	if err != nil {
		fail(c, err)
		return
	}
	var in types.SimulationAdjustment
	if err = bind(c, &in); err != nil {
		fail(c, err)
		return
	}
	v, err := h.service.PreviewOpportunitySimulation(c.Request.Context(), shopID(c), id, in)
	send(c, v, err)
}
func (h *Handler) StartSimulationProposal(c *gin.Context) {
	id, err := paramID(c, "opportunity_id")
	if err != nil {
		fail(c, err)
		return
	}
	writeBody(c, 200, func(in types.SimulationStart, m types.Mutation) (types.MutationResult, error) {
		return h.service.StartOpportunitySimulation(c.Request.Context(), shopID(c), id, in, m)
	})
}
