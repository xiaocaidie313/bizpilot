package handler

import (
	"bizpilot/internal/types"
	"context"
	"github.com/gin-gonic/gin"
	"strconv"
)

func (h *Handler) ListConversations(c *gin.Context) {
	v, e := h.service.ListConversations(c.Request.Context(), shopID(c), types.Query(c.Request.URL.Query()))
	send(c, v, e)
}
func (h *Handler) CreateConversation(c *gin.Context) {
	writeBody(c, 201, func(in types.ConversationInput, m types.Mutation) (types.MutationResult, error) {
		return h.service.CreateConversation(c.Request.Context(), shopID(c), in, m)
	})
}
func (h *Handler) GetConversation(c *gin.Context) {
	id, e := paramID(c, "conversation_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetConversation(c.Request.Context(), shopID(c), id)
	send(c, v, e)
}
func (h *Handler) DeleteConversation(c *gin.Context) {
	id, e := paramID(c, "conversation_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.DeleteConversation(c.Request.Context(), shopID(c), id)
	send(c, v, e)
}
func (h *Handler) ConversationMessages(c *gin.Context) {
	id, e := paramID(c, "conversation_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.ConversationMessages(c.Request.Context(), shopID(c), id, types.Query(c.Request.URL.Query()))
	send(c, v, e)
}
func (h *Handler) ConversationChat(c *gin.Context) {
	id, e := paramID(c, "conversation_id")
	if e != nil {
		fail(c, e)
		return
	}
	var in types.PersistentChatInput
	if e = bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	if in.ClientRequestID == "" {
		in.ClientRequestID = c.GetHeader("Idempotency-Key")
	}
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	stream, run, e := h.service.OpenConversationStream(ctx, shopID(c), id, in)
	if e != nil {
		fail(c, e)
		return
	}
	defer stream.Close()
	c.Header("X-Agent-Run-ID", strconv.FormatUint(uint64(run.ID), 10))
	writeChatStream(c, ctx, stream, nil)
}
func (h *Handler) GetAgentRun(c *gin.Context) {
	id, e := paramID(c, "run_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetAgentRun(c.Request.Context(), shopID(c), id)
	send(c, v, e)
}
func (h *Handler) CancelAgentRun(c *gin.Context) {
	id, e := paramID(c, "run_id")
	if e != nil {
		fail(c, e)
		return
	}
	var in types.PurchaseReceiptInput
	if e = bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.CancelAgentRun(c.Request.Context(), shopID(c), id)
	send(c, v, e)
}

func (h *Handler) GetConversationSummary(c *gin.Context) {
	id, e := paramID(c, "conversation_id")
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetConversationSummary(c.Request.Context(), shopID(c), id)
	send(c, v, e)
}

func (h *Handler) ResolveConversation(c *gin.Context) {
	q := types.Query(c.Request.URL.Query())
	id := uint64(0)
	if text := q.Query("scope_id"); text != "" {
		value, err := strconv.ParseUint(text, 10, 63)
		if err != nil {
			fail(c, bad("scope_id无效"))
			return
		}
		id = value
	}
	kind := q.Query("scope_type")
	if kind == "" {
		kind = "global"
	}
	value, err := h.service.ResolveConversation(c.Request.Context(), shopID(c), types.ConversationScope{Type: kind, ID: uint(id)})
	send(c, value, err)
}
