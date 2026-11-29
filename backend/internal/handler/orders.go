package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListOrders(c *gin.Context) {
	result, err := h.service.ListOrders(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) CreateOrder(c *gin.Context) {
	writeBody[types.OrderInput](c, 201, func(in types.OrderInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateOrder(c.Request.Context(), shopID(c), in, m)
	})
}

func (h *Handler) GetOrder(c *gin.Context) {
	id, e := paramID(c, "order_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.GetOrder(c.Request.Context(), shopID(c), id)
	send(c, result, err)
}

func (h *Handler) PatchOrder(c *gin.Context) {
	id, e := paramID(c, "order_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody[types.OrderPatch](c, 200, func(in types.OrderPatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchOrder(c.Request.Context(), shopID(c), id, in, m)
	})
}

func (h *Handler) CustomerOrders(c *gin.Context) {
	id, e := paramID(c, "customer_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.CustomerOrders(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) ListAdjustments(c *gin.Context) {
	result, err := h.service.ListAdjustments(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) CreateAdjustment(c *gin.Context) {
	writeBody[types.AdjustmentInput](c, 201, func(in types.AdjustmentInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateAdjustment(c.Request.Context(), shopID(c), in, m)
	})
}

func (h *Handler) GetAdjustment(c *gin.Context) {
	id, e := paramID(c, "adjustment_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.GetAdjustment(c.Request.Context(), shopID(c), id)
	send(c, result, err)
}

func (h *Handler) CreateRefund(c *gin.Context) {
	id, e := paramID(c, "order_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody[types.RefundInput](c, 201, func(in types.RefundInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateRefund(c.Request.Context(), shopID(c), id, in, m)
	})
}

func (h *Handler) ListRefunds(c *gin.Context) {
	id, e := paramID(c, "order_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.ListRefunds(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, result, err)
}
