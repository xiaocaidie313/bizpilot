package handler

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
)

func (h *Handler) ListReviews(c *gin.Context) {
	result, err := h.service.ListReviews(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, result, err)
}

func (h *Handler) CreateReview(c *gin.Context) {
	id, e := paramID(c, "order_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody[types.ReviewInput](c, 201, func(in types.ReviewInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateReview(c.Request.Context(), shopID(c), id, in, m)
	})
}

func (h *Handler) GetReview(c *gin.Context) {
	id, e := paramID(c, "review_id")
	if e != nil {
		fail(c, e)
		return
	}
	result, err := h.service.GetReview(c.Request.Context(), shopID(c), id)
	send(c, result, err)
}

func (h *Handler) PatchReview(c *gin.Context) {
	id, e := paramID(c, "review_id")
	if e != nil {
		fail(c, e)
		return
	}
	writeBody[types.ReviewPatch](c, 200, func(in types.ReviewPatch, m types.Mutation) (types.MutationResult, error) {
		return h.service.PatchReview(c.Request.Context(), shopID(c), id, in, m)
	})
}

func (h *Handler) DeleteReview(c *gin.Context) {
	id, e := paramID(c, "review_id")
	if e != nil {
		fail(c, e)
		return
	}
	if e = h.service.DeleteReview(c.Request.Context(), shopID(c), id); e != nil {
		fail(c, e)
		return
	}
	c.Status(204)
}
