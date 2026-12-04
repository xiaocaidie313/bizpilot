package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListPurchaseOrders(c *gin.Context) {
	result, err := h.service.ListPurchaseOrders(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}
func (h *Handler) CreatePurchaseOrder(c *gin.Context) {
	writeBody(c, 201, func(in types.PurchaseInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreatePurchaseOrder(c.Request.Context(), shopID(c), in, m)
	})
}
func (h *Handler) GetPurchaseOrder(c *gin.Context) {
	id, err := paramID(c, "purchase_id")
	if err != nil {
		fail(c, err)
		return
	}
	result, err := h.service.GetPurchaseOrder(c.Request.Context(), shopID(c), id)
	send(c, result, err)
}
func (h *Handler) PatchPurchaseOrder(c *gin.Context) {
	id, err := paramID(c, "purchase_id")
	if err != nil {
		fail(c, err)
		return
	}
	writeBody(c, 200, func(in types.PurchasePatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchPurchaseOrder(c.Request.Context(), shopID(c), id, in, m)
	})
}
func (h *Handler) ReceivePurchase(c *gin.Context) {
	id, err := paramID(c, "purchase_id")
	if err != nil {
		fail(c, err)
		return
	}
	writeBody(c, 201, func(_ types.PurchaseReceiptInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.ReceivePurchase(c.Request.Context(), shopID(c), id, m)
	})
}
func (h *Handler) GetPurchaseReceipt(c *gin.Context) {
	order, err := paramID(c, "purchase_id")
	if err != nil {
		fail(c, err)
		return
	}
	id, err := paramID(c, "receipt_id")
	if err != nil {
		fail(c, err)
		return
	}
	result, err := h.service.GetPurchaseReceipt(c.Request.Context(), shopID(c), order, id)
	send(c, result, err)
}
