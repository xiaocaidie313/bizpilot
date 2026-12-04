package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListBusinessTasks(c *gin.Context) {
	result, err := h.service.ListBusinessTasks(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}
func (h *Handler) CreateBusinessTask(c *gin.Context) {
	writeBody(c, 201, func(in types.BusinessTaskInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateBusinessTask(c.Request.Context(), shopID(c), in, m)
	})
}
func (h *Handler) GetBusinessTask(c *gin.Context) {
	id, err := paramID(c, "task_id")
	if err != nil {
		fail(c, err)
		return
	}
	result, err := h.service.GetBusinessTask(c.Request.Context(), shopID(c), id)
	send(c, result, err)
}
func (h *Handler) PatchBusinessTask(c *gin.Context) {
	id, err := paramID(c, "task_id")
	if err != nil {
		fail(c, err)
		return
	}
	writeBody(c, 200, func(in types.BusinessTaskPatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchBusinessTask(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) ReplanBusinessTask(c *gin.Context) {
	id, err := paramID(c, "task_id")
	if err != nil {
		fail(c, err)
		return
	}
	writeBody(c, 200, func(in types.BusinessTaskReplan, m types.Mutation) (types.MutationResult, error) {
		return h.service.ReplanBusinessTask(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) ApproveBusinessAction(c *gin.Context) {
	id, err := paramID(c, "action_id")
	if err != nil {
		fail(c, err)
		return
	}
	writeBody(c, 200, func(in types.BusinessActionConfirm, m types.Mutation) (types.MutationResult, error) {
		return h.service.ApproveBusinessAction(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) ExecuteBusinessAction(c *gin.Context) {
	id, err := paramID(c, "action_id")
	if err != nil {
		fail(c, err)
		return
	}
	writeBody(c, 200, func(in types.BusinessActionConfirm, m types.Mutation) (types.MutationResult, error) {
		return h.service.ExecuteBusinessAction(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) ObserveBusinessTask(c *gin.Context) {
	id, err := paramID(c, "task_id")
	if err != nil {
		fail(c, err)
		return
	}
	writeBody(c, 201, func(_ types.PurchaseReceiptInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.ObserveBusinessTask(c.Request.Context(), shopID(c), id, m)
	})
}
func (h *Handler) GetBusinessObservation(c *gin.Context) {
	task, err := paramID(c, "task_id")
	if err != nil {
		fail(c, err)
		return
	}
	id, err := paramID(c, "observation_id")
	if err != nil {
		fail(c, err)
		return
	}
	result, err := h.service.GetBusinessObservation(c.Request.Context(), shopID(c), task, id)
	send(c, result, err)
}
