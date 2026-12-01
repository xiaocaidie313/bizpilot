package handler

import (
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"io"
	"time"
)

// 聊天接口----普通请求返回 JSON stream=true 时逐块返回 SSE
func (h *Handler) ChatCompletions(c *gin.Context) {
	var in types.ChatInput
	if err := bind(c, &in); err != nil {
		fail(c, err)
		return
	}
	if !in.Stream {
		response, err := h.service.Chat(c.Request.Context(), in)
		if err != nil {
			if c.Request.Context().Err() == nil {
				fail(c, err)
			}
			return
		}
		c.JSON(200, response)
		return
	}
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	stream, err := h.service.OpenChatStream(ctx, in)
	if err != nil {
		if ctx.Err() == nil {
			fail(c, err)
		}
		return
	}
	defer stream.Close()
	writeChatStream(c, ctx, stream, nil)
}

// ShopChatStream is the default endpoint used by frontend/src/features/chat.
func (h *Handler) ShopChatStream(c *gin.Context) {
	var in types.ShopChatInput
	if err := bind(c, &in); err != nil {
		fail(c, err)
		return
	}
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	stream, conversationID, err := h.service.OpenShopChatStream(ctx, shopID(c), in)
	if err != nil {
		if ctx.Err() == nil {
			fail(c, err)
		}
		return
	}
	defer stream.Close()
	writeChatStream(c, ctx, stream, conversationID)
}

func writeChatStream(c *gin.Context, ctx context.Context, stream types.ChatStream, conversationID json.RawMessage) {
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(200)
	c.Writer.Flush()
	if len(conversationID) > 0 {
		payload, _ := json.Marshal(gin.H{"conversation_id": conversationID})
		if _, err := fmt.Fprintf(c.Writer, "event: meta\ndata: %s\n\n", payload); err != nil {
			return
		}
		c.Writer.Flush()
	}
	type result struct {
		data json.RawMessage
		err  error
	}
	events := make(chan result)
	go func() {
		for {
			data, err := stream.Next()
			select {
			case events <- result{data, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			if _, err := io.WriteString(c.Writer, ": ping\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		case item := <-events:
			if errors.Is(item.err, io.EOF) {
				if _, err := io.WriteString(c.Writer, "data: [DONE]\n\n"); err == nil {
					c.Writer.Flush()
				}
				return
			}
			if item.err != nil {
				if ctx.Err() != nil {
					return
				}
				failure := service.ChatError(item.err)
				var business *types.BusinessError
				if !errors.As(failure, &business) {
					business = &types.BusinessError{Code: "MODEL_STREAM_INTERRUPTED", Message: "模型响应已中断"}
				}
				payload, _ := json.Marshal(gin.H{"error": gin.H{"code": business.Code, "message": business.Message, "request_id": c.GetString("request_id")}})
				if _, err := fmt.Fprintf(c.Writer, "event: error\ndata: %s\n\n", payload); err == nil {
					c.Writer.Flush()
				}
				return
			}
			if _, err := fmt.Fprintf(c.Writer, "data: %s\n\n", item.data); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}
