package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/cloudwego/eino/schema"
	"strings"
	"time"
	"unicode/utf8"
)

func clipped(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
func (s *Service) CreateConversation(ctx context.Context, shop uint, in types.ConversationInput, m types.Mutation) (types.MutationResult, error) {
	if in.ScopeType != "" {
		return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
			value, err := createScopedConversation(tx, shop, in)
			return &value, err
		})
	}
	if in.ScopeID != nil {
		return types.MutationResult{}, bad("scope_id需要同时提供scope_type")
	}
	in.Title = strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(in.Title) > 100 {
		return types.MutationResult{}, bad("会话标题最多100字")
	}
	if in.Title == "" {
		in.Title = "新对话"
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		v := types.Conversation{ShopID: shop, Title: in.Title}
		err := tx.CreateConversation(&v)
		return &v, err
	})
}
func (s *Service) ListConversations(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "page", "page_size", "scope_type", "scope_id"); err != nil {
		return types.Response{}, err
	}
	opt, err := options(q, map[string]string{"updated_at": "updated_at"}, "updated_at")
	if err != nil {
		return types.Response{}, err
	}
	kind := q.Query("scope_type")
	id := uint(0)
	if kind != "" && kind != "global" && kind != "opportunity" {
		return types.Response{}, bad("会话范围无效")
	}
	if kind == "opportunity" {
		value, e := queryInt(q, "scope_id", 0, 1, 1<<62)
		if e != nil {
			return types.Response{}, e
		}
		id = uint(value)
	}
	rows, page, err := s.repo.WithContext(ctx).ListScopedConversations(shop, kind, id, opt)
	return types.Response{Data: rows, Pagination: &page}, err
}
func (s *Service) GetConversation(ctx context.Context, shop, id uint) (types.Response, error) {
	v, err := s.repo.WithContext(ctx).GetConversation(shop, id, false)
	return response(v, err)
}
func rawJSON(s string) json.RawMessage {
	if !json.Valid([]byte(s)) {
		return json.RawMessage(`null`)
	}
	return json.RawMessage(s)
}
func messageView(m types.ConversationMessage) types.ConversationMessageView {
	return types.ConversationMessageView{ID: m.ID, ConversationID: m.ConversationID, Seq: m.Seq, RunID: m.RunID, Role: m.Role, ContentJSON: rawJSON(m.ContentJSON), CreatedAt: m.CreatedAt}
}
func runView(tx *repo.Repository, r types.AgentRun) (types.AgentRunView, error) {
	v := types.AgentRunView{AgentRun: r, PageContext: rawJSON(r.ContextJSON), ToolCalls: []types.AgentToolCallView{}}
	calls, err := tx.AgentToolCalls(r.ID)
	if err != nil {
		return v, err
	}
	for _, c := range calls {
		v.ToolCalls = append(v.ToolCalls, types.AgentToolCallView{ID: c.ID, RunID: c.RunID, ProviderCallID: c.ProviderCallID, Name: c.Name, Label: c.Label, Arguments: rawJSON(c.ArgumentsJSON), Result: rawJSON(c.ResultJSON), Status: c.Status, ErrorCode: c.ErrorCode, ErrorMessage: c.ErrorMessage, DurationMS: c.DurationMS, CreatedAt: c.CreatedAt})
	}
	return v, nil
}
func (s *Service) ConversationMessages(ctx context.Context, shop, id uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "before_seq", "limit"); err != nil {
		return types.Response{}, err
	}
	before, err := queryInt(q, "before_seq", 0, 1, 1<<62)
	if q.Query("before_seq") == "" {
		before = 0
		err = nil
	}
	if err != nil {
		return types.Response{}, err
	}
	limit, err := queryInt(q, "limit", 100, 1, 200)
	if err != nil {
		return types.Response{}, err
	}
	out := types.Response{}
	err = s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		c, e := tx.GetConversation(shop, id, false)
		if e != nil {
			return e
		}
		rows, e := tx.ConversationMessages(id, before, int(limit)+1)
		if e != nil {
			return e
		}
		hasMore := len(rows) > int(limit)
		if hasMore {
			rows = rows[1:]
		}
		views := []types.ConversationMessageView{}
		ids := []uint{}
		seen := map[uint]bool{}
		for _, m := range rows {
			views = append(views, messageView(m))
			if !seen[m.RunID] {
				ids = append(ids, m.RunID)
				seen[m.RunID] = true
			}
		}
		if c.ActiveRunID != nil && !seen[*c.ActiveRunID] {
			ids = append(ids, *c.ActiveRunID)
		}
		runs, e := tx.ConversationRuns(id, ids)
		if e != nil {
			return e
		}
		runViews := []types.AgentRunView{}
		for _, r := range runs {
			v, e := runView(tx, r)
			if e != nil {
				return e
			}
			runViews = append(runViews, v)
		}
		oldest := int64(0)
		if len(rows) > 0 {
			oldest = rows[0].Seq
		}
		out = types.Response{Data: views, Meta: types.Map{"conversation": c, "runs": runViews, "has_more": hasMore, "oldest_seq": oldest}}
		return nil
	})
	return out, err
}
func (s *Service) GetAgentRun(ctx context.Context, shop, id uint) (types.Response, error) {
	r, err := s.repo.WithContext(ctx).GetAgentRun(shop, id)
	if err != nil {
		return types.Response{}, err
	}
	v, err := runView(s.repo.WithContext(ctx), r)
	return response(v, err)
}
func (s *Service) finishAgentRun(ctx context.Context, run types.AgentRun, status, code, message, partial string) error {
	return s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
		c, err := tx.GetConversation(run.ShopID, run.ConversationID, true)
		if err != nil {
			return err
		}
		r, err := tx.GetAgentRun(run.ShopID, run.ID)
		if err != nil {
			return err
		}
		if r.Status != "running" {
			return nil
		}
		now := time.Now()
		if err = tx.UpdateAgentRun(&r, map[string]any{"status": status, "error_code": code, "error_message": message, "partial_content": partial, "finished_at": now}); err != nil {
			return err
		}
		if err = tx.FinishRunningTools(r.ID, "stopped", now); err != nil {
			return err
		}
		if c.ActiveRunID != nil && *c.ActiveRunID == r.ID {
			return tx.UpdateConversation(&c, map[string]any{"active_run_id": nil, "updated_at": now})
		}
		return nil
	})
}
func (s *Service) CancelAgentRun(ctx context.Context, shop, id uint) (types.Response, error) {
	r, err := s.repo.WithContext(ctx).GetAgentRun(shop, id)
	if err != nil {
		return types.Response{}, err
	}
	if r.Status == "running" {
		if err = s.finishAgentRun(ctx, r, "canceled", "RUN_CANCELED", "用户取消了执行", r.PartialContent); err != nil {
			return types.Response{}, err
		}
	}
	if value, ok := s.agentCancels.Load(id); ok {
		value.(context.CancelFunc)()
	}
	return s.GetAgentRun(ctx, shop, id)
}
func (s *Service) DeleteConversation(ctx context.Context, shop, id uint) (types.Response, error) {
	c, err := s.repo.WithContext(ctx).GetConversation(shop, id, false)
	if err != nil {
		return types.Response{}, err
	}
	if c.ActiveRunID != nil {
		if _, err = s.CancelAgentRun(ctx, shop, *c.ActiveRunID); err != nil {
			return types.Response{}, err
		}
	}
	err = s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
		if _, e := tx.GetConversation(shop, id, true); e != nil {
			return e
		}
		return tx.DeleteConversationData(id)
	})
	return response(types.Map{"id": id, "deleted": true}, err)
}
func (s *Service) validatePageContext(ctx context.Context, shop uint, in types.ChatContext) error {
	if in.ShopID != shop || strings.TrimSpace(in.Module) == "" || !strings.HasPrefix(in.Path, "/") || len(in.Module) > 50 || len(in.Path) > 500 {
		return bad("页面上下文店铺/模块/路径无效")
	}
	tx := s.repo.WithContext(ctx)
	if in.SelectedProductID != nil {
		if *in.SelectedProductID == 0 {
			return bad("商品编号无效")
		}
		if _, err := tx.GetProduct(shop, *in.SelectedProductID, false, false); err != nil {
			return err
		}
	}
	if in.SelectedOpportunityID != nil {
		if _, err := tx.GetOpportunity(shop, *in.SelectedOpportunityID, false); err != nil {
			return err
		}
	}
	if in.SelectedTaskID != nil {
		if _, err := tx.GetBusinessTask(shop, *in.SelectedTaskID, false); err != nil {
			return err
		}
	}
	if in.DateRange != nil {
		r := in.DateRange
		if r.Start.IsZero() || r.End.IsZero() || !r.Start.Before(r.End) || r.End.Sub(r.Start) > 366*24*time.Hour {
			return bad("页面日期范围需有效且不超过366天")
		}
	}
	if len(in.Filters) > 20 {
		return bad("页面筛选项过多")
	}
	for key, value := range in.Filters {
		if len(key) > 60 || utf8.RuneCountInString(value) > 200 {
			return bad("页面筛选字段过长")
		}
	}
	return s.checkInventorySignalContext(ctx, shop, in.InventorySignal)
}
func (s *Service) beginAgentRun(ctx context.Context, shop, conversation uint, in types.PersistentChatInput, leaseDuration time.Duration) (types.AgentRun, bool, error) {
	var result types.AgentRun
	replay := false
	hashInput := in
	// Keep omitted max_tokens stable across the change from the legacy 2048 default.
	// This marker is only for request replay, never the provider output budget.
	if hashInput.MaxTokens == 0 {
		hashInput.MaxTokens = 2048
	}
	raw, _ := json.Marshal(hashInput)
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	page, _ := json.Marshal(in.Context)
	err := s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
		c, err := tx.GetConversation(shop, conversation, true)
		if err != nil {
			return err
		}
		if c.ScopeType == "opportunity" && (c.ScopeID == nil || contextOpportunity(in.Context) != *c.ScopeID) {
			return conflict("CONVERSATION_SCOPE_MISMATCH", "当前页面对象与会话不一致，请切回对应机会对话")
		}
		old, err := tx.FindAgentRequest(conversation, in.ClientRequestID)
		if err != nil {
			return err
		}
		if old != nil {
			if old.RequestHash != hash {
				return conflict("IDEMPOTENCY_CONFLICT", "相同请求编号不能提交不同消息")
			}
			result = *old
			replay = true
			if old.Status == "running" {
				return conflict("RUN_ALREADY_RUNNING", "此请求已在执行，请刷新当前会话")
			}
			return nil
		}
		if c.ActiveRunID != nil {
			active, e := tx.GetAgentRun(shop, *c.ActiveRunID)
			if e != nil {
				return e
			}
			if active.Status == "running" && time.Now().Before(active.LeaseUntil) {
				return conflict("CONVERSATION_BUSY", "当前会话已有执行，请等待或取消")
			}
			if active.Status == "running" {
				now := time.Now()
				if e = tx.UpdateAgentRun(&active, map[string]any{"status": "failed", "error_code": "RUN_INTERRUPTED", "error_message": "上次执行中断或服务已重启", "finished_at": now}); e != nil {
					return e
				}
				if e = tx.FinishRunningTools(active.ID, "stopped", now); e != nil {
					return e
				}
			}
		}
		modelName := "unknown"
		if model, ok := s.chat.(interface{ ModelName() string }); ok {
			modelName = model.ModelName()
		}
		run := types.AgentRun{ShopID: shop, ConversationID: conversation, ClientRequestID: in.ClientRequestID, RequestHash: hash, Status: "running", Model: modelName, ContextJSON: string(page), RetryOfRunID: in.RetryOfRunID, LeaseUntil: time.Now().Add(leaseDuration + 30*time.Second)}
		if in.RetryOfRunID != nil {
			previous, e := tx.GetAgentRun(shop, *in.RetryOfRunID)
			if e != nil {
				return e
			}
			if previous.ConversationID != conversation || (previous.Status != "failed" && previous.Status != "canceled" && !(previous.Status == "completed" && inventory.HasToolProtocol(previous.PartialContent))) {
				return conflict("RUN_NOT_RETRYABLE", "只能重试本会话失败或取消的执行")
			}
			latest, e := tx.LatestConversationUser(conversation)
			if e != nil {
				return e
			}
			if latest.ID != previous.UserMessageID {
				return conflict("RETRY_SUPERSEDED", "会话已有后续问题，不能重试旧执行")
			}
			run.UserMessageID = previous.UserMessageID
		}
		if err = tx.CreateAgentRun(&run); err != nil {
			return err
		}
		if in.RetryOfRunID == nil {
			content, _ := json.Marshal(schema.UserMessage(in.Message))
			m := types.ConversationMessage{RunID: run.ID, Role: "user", ContentJSON: string(content)}
			if err = tx.AppendConversationMessage(&c, &m); err != nil {
				return err
			}
			run.UserMessageID = m.ID
			if err = tx.UpdateAgentRun(&run, map[string]any{"user_message_id": m.ID}); err != nil {
				return err
			}
		}
		title := c.Title
		if title == "新对话" {
			if in.Message != "" {
				title = clipped(in.Message, 30)
			}
		}
		if err = tx.UpdateConversation(&c, map[string]any{"active_run_id": run.ID, "title": title, "updated_at": time.Now()}); err != nil {
			return err
		}
		result = run
		return nil
	})
	return result, replay, err
}

func cleanModelMessage(m *schema.Message) *schema.Message {
	if m == nil {
		return nil
	}
	clean := &schema.Message{Role: m.Role, Content: m.Content, Name: m.Name, ToolCalls: m.ToolCalls, ToolCallID: m.ToolCallID}
	if m.ResponseMeta != nil {
		clean.ResponseMeta = &schema.ResponseMeta{FinishReason: m.ResponseMeta.FinishReason, Usage: m.ResponseMeta.Usage}
	}
	return clean
}
func (s *Service) recordAgentEvent(ctx context.Context, run types.AgentRun, event inventory.Event, partial string) error {
	return s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
		c, err := tx.GetConversation(run.ShopID, run.ConversationID, true)
		if err != nil {
			return err
		}
		r, err := tx.GetAgentRun(run.ShopID, run.ID)
		if err != nil {
			return err
		}
		if r.Status != "running" || c.ActiveRunID == nil || *c.ActiveRunID != r.ID {
			return context.Canceled
		}
		values := map[string]any{"model_requests": event.ModelRequests, "tool_executions": event.ToolCalls, "partial_content": partial}
		appendMessage := func(m *schema.Message) error {
			raw, err := json.Marshal(cleanModelMessage(m))
			if err != nil {
				return err
			}
			value := types.ConversationMessage{RunID: r.ID, Role: string(m.Role), ContentJSON: string(raw)}
			return tx.AppendConversationMessage(&c, &value)
		}
		switch event.Type {
		case "model_message":
			if event.Message == nil {
				return bad("模型消息缺失")
			}
			if err = appendMessage(event.Message); err != nil {
				return err
			}
			for _, call := range event.Message.ToolCalls {
				if call.ID == "" {
					return bad("工具调用缺少ID")
				}
				args := call.Function.Arguments
				if !json.Valid([]byte(args)) {
					encoded, _ := json.Marshal(args)
					args = string(encoded)
				}
				label := call.Function.Name
				for _, definition := range s.conversationTools(run.ShopID, run.ConversationID) {
					if definition.Name == call.Function.Name {
						label = definition.Label
						break
					}
				}
				audit := types.AgentToolCall{ConversationID: c.ID, RunID: r.ID, ProviderCallID: call.ID, Name: call.Function.Name, Label: label, ArgumentsJSON: args, Status: "queued"}
				if inventory.HasToolProtocol(event.Message.Content) || event.Message.ResponseMeta != nil && event.Message.ResponseMeta.FinishReason == "length" {
					now := time.Now()
					audit.Status = "stopped"
					audit.ErrorCode = "INVALID_MODEL_TOOL_PROTOCOL"
					audit.ErrorMessage = "模型混入内部调用标记，本次调用未执行"
					if event.Message.ResponseMeta != nil && event.Message.ResponseMeta.FinishReason == "length" {
						audit.ErrorCode = "MODEL_OUTPUT_TRUNCATED"
						audit.ErrorMessage = "模型参数输出未完成，本次调用未执行"
					}
					audit.FinishedAt = &now
				}
				if err = tx.CreateAgentToolCall(&audit); err != nil {
					return err
				}
			}

			if event.Message.ResponseMeta != nil && event.Message.ResponseMeta.Usage != nil {
				u := event.Message.ResponseMeta.Usage
				p, c := u.PromptTokens, u.CompletionTokens
				if r.PromptTokens != nil {
					p += *r.PromptTokens
				}
				if r.CompletionTokens != nil {
					c += *r.CompletionTokens
				}
				values["prompt_tokens"] = p
				values["completion_tokens"] = c
			}
		case "tool_start":
			if event.CallID == "" {
				return bad("模型工具调用缺少ID")
			}
			v, e := tx.GetAgentToolCall(r.ID, event.CallID)
			if e != nil {
				return e
			}
			if v.Status != "queued" {
				return conflict("TOOL_ALREADY_STARTED", "工具调用不能重复执行")
			}
			if err = tx.UpdateAgentToolCall(&v, map[string]any{"status": "running", "started_at": time.Now(), "label": event.Label}); err != nil {
				return err
			}
		case "tool_result", "tool_error":
			v, e := tx.GetAgentToolCall(r.ID, event.CallID)
			if e != nil {
				return e
			}
			now := time.Now()
			status := "success"
			result := event.Result
			code, message := "", ""
			if event.Error != nil {
				status = "error"
				code = event.Error.Code
				message = event.Error.Message
				result, _ = json.Marshal(types.Map{"error": event.Error})
			}
			if !json.Valid(result) {
				return bad("工具结果不是有效JSON")
			}
			if err = tx.UpdateAgentToolCall(&v, map[string]any{"status": status, "result_json": string(result), "error_code": code, "error_message": message, "finished_at": now, "duration_ms": toolDuration(v, now)}); err != nil {
				return err
			}
			if err = appendMessage(&schema.Message{Role: schema.Tool, Content: string(result), ToolCallID: event.CallID}); err != nil {
				return err
			}
		}
		return tx.UpdateAgentRun(&r, values)
	})
}

func (s *Service) OpenConversationStream(parent context.Context, shop, conversation uint, in types.PersistentChatInput) (types.ChatStream, types.AgentRun, error) {
	limits, limitErr := inventory.LimitsFromEnv()
	if limitErr != nil {
		return nil, types.AgentRun{}, &types.BusinessError{Status: 503, Code: "AGENT_LIMITS_INVALID", Message: limitErr.Error()}
	}
	recoveryMax := limits.RecoveryOutputTokens
	in.Message = strings.TrimSpace(in.Message)
	if in.MaxTokens > 0 {
		recoveryMax = in.MaxTokens
	}
	outputTokens := in.MaxTokens
	if outputTokens == 0 {
		outputTokens = limits.OutputTokens
	}
	if in.ClientRequestID == "" || len(in.ClientRequestID) > 128 || strings.ContainsAny(in.ClientRequestID, "\r\n") || ((in.Message == "") == (in.RetryOfRunID == nil)) || utf8.RuneCountInString(in.Message) > 10000 || in.MaxTokens < 0 || in.MaxTokens > inventory.MaximumOutputTokens {
		return nil, types.AgentRun{}, bad("请求编号、消息或重试编号无效；消息最多10000字，输出最多16384token")
	}
	if in.Temperature != nil && (*in.Temperature < 0 || *in.Temperature > 2) {
		return nil, types.AgentRun{}, bad("temperature范围0至2")
	}
	normalizedContext, contextErr := s.normalizePageContext(parent, shop, in.Context)
	if contextErr != nil {
		return nil, types.AgentRun{}, contextErr
	}
	in.Context = normalizedContext
	if err := s.validatePageContext(parent, shop, in.Context); err != nil {
		return nil, types.AgentRun{}, err
	}
	run, replay, err := s.beginAgentRun(parent, shop, conversation, in, limits.Timeout)
	if err != nil {
		return nil, run, err
	}
	ctx, cancel := context.WithTimeout(context.WithValue(parent, activeAgentRunKey{}, run.ID), limits.Timeout)
	packets := make(chan agentPacket)
	stream := &inventoryStream{ctx: ctx, cancel: cancel, events: packets}
	if !replay {
		s.agentCancels.Store(run.ID, context.CancelFunc(cancel))
	}
	go func() {
		defer close(packets)
		if !replay {
			defer s.agentCancels.Delete(run.ID)
		}
		emitRaw := func(v any) error {
			raw, e := json.Marshal(v)
			if e != nil {
				return e
			}
			select {
			case packets <- agentPacket{data: raw}:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		terminalError := func(code, message string) {
			_ = emitRaw(types.Map{"type": "run_failed", "run_id": run.ID, "status": "failed", "error": types.Map{"code": code, "message": message}})
		}
		if err := emitRaw(types.Map{"type": "run_started", "run_id": run.ID, "conversation_id": conversation, "status": run.Status, "replayed": replay}); err != nil {
			if !replay {
				s.finishAgentRun(context.Background(), run, "canceled", "RUN_CANCELED", "连接已关闭", "")
			}
			return
		}
		if replay {
			view, e := runView(s.repo.WithContext(ctx), run)
			if e != nil {
				terminalError("HISTORY_UNAVAILABLE", "历史执行读取失败")
				return
			}
			for _, t := range view.ToolCalls {
				_ = emitRaw(types.Map{"type": "tool_start", "call_id": t.ProviderCallID, "tool": t.Name, "label": t.Label, "arguments": t.Arguments})
				if t.Status == "success" {
					_ = emitRaw(types.Map{"type": "tool_result", "call_id": t.ProviderCallID, "tool": t.Name, "label": t.Label, "arguments": t.Arguments, "result": t.Result})
				} else {
					_ = emitRaw(types.Map{"type": "tool_error", "call_id": t.ProviderCallID, "tool": t.Name, "label": t.Label, "arguments": t.Arguments, "error": types.Map{"code": t.ErrorCode, "message": t.ErrorMessage}})
				}
			}
			if run.Status != "completed" {
				terminalError(run.ErrorCode, run.ErrorMessage)
				return
			}
			if inventory.HasToolProtocol(run.PartialContent) {
				terminalError("AGENT_TOOL_PROTOCOL_ERROR", "旧回复包含未执行的工具调用标记，不能确认保存成功；请重新生成或查看已有草稿")
				return
			}
			_ = emitRaw(types.Map{"type": "replace", "text": run.PartialContent})
			_ = emitRaw(types.Map{"type": "run_finished", "run_id": run.ID, "status": "completed"})
			return
		}
		partial := ""
		success := false
		var failure error
		defer func() {
			if success {
				return
			}
			code, message, status := "AGENT_EXECUTION_FAILED", "执行失败，请检查记录后重试", "failed"
			if ctx.Err() != nil || errors.Is(failure, context.Canceled) {
				status = "canceled"
				code = "RUN_CANCELED"
				message = "执行已取消或连接断开"
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					status = "failed"
					code = "AGENT_TIMEOUT"
					message = fmt.Sprintf("执行超过本轮时限（%d秒）", int(limits.Timeout.Seconds()))
				}
			} else {
				// Share the safe classifier with legacy chat; never discard an empty,
				// truncated or provider-specific failure as a generic execution error.
				var business *types.BusinessError
				if errors.As(ChatError(failure), &business) {
					code, message = business.Code, business.Message
				}
				if errors.Is(failure, inventory.ErrContextBudget) {
					code = "CONTEXT_BUDGET_EXCEEDED"
					message = "已自动整理历史和工具结果，但当前必要依据仍超过上下文预算；原始记录已保存，可按具体商品或来源分步调查"
				}
			}
			finishCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			_ = s.finishAgentRun(finishCtx, run, status, code, message, partial)
			if ctx.Err() == nil {
				terminalError(code, message)
			}
		}()
		source, ok := s.chat.(inventoryModelSource)
		if !ok || source.InventoryModel() == nil {
			failure = chatUnavailable()
			return
		}
		messages, contextText, estimate, e := s.buildConversationContext(ctx, run, in.Context)
		if e != nil {
			failure = e
			return
		}
		if e = s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
			return tx.UpdateAgentRun(&run, map[string]any{"context_estimate": estimate})
		}); e != nil {
			failure = e
			return
		}
		// A database cancellation from another instance stops the in-flight provider call.
		watchDone := make(chan struct{})
		defer close(watchDone)
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-watchDone:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					r, e := s.repo.WithContext(ctx).GetAgentRun(shop, run.ID)
					if e == nil && r.Status != "running" {
						cancel()
						return
					}
				}
			}
		}()
		var investigation *inventory.Investigation
		if in.Context.InventorySignal != nil {
			v := in.Context.InventorySignal
			investigation = &inventory.Investigation{ProductID: v.ProductID, Kind: string(v.Kind), Threshold: *v.Threshold}
		}
		failure = inventory.Run(ctx, source.InventoryModel(), inventory.Request{Messages: messages, Page: in.Context.Module, Path: in.Context.Path, MaxTokens: outputTokens, RecoveryMaxTokens: recoveryMax, Limits: limits, Temperature: in.Temperature, Investigation: investigation, OpportunityID: in.Context.SelectedOpportunityID, ContextText: contextText, Trace: true, Streaming: true, RunID: run.ID, InputBudget: s.contextBudget - toolDefinitionSize(s.conversationTools(shop, conversation)) - 4096}, s.conversationTools(shop, conversation), func(event inventory.Event) error {
			if event.Type == "delta" {
				partial += event.Text
			}
			if event.Type == "replace" {
				partial = event.Text
			}
			if err := s.recordAgentEvent(ctx, run, event, partial); err != nil {
				return err
			}
			if event.Type == "model_message" {
				return nil
			}
			return emitRaw(event)
		})
		if failure != nil {
			return
		}
		finishCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if failure = s.finishAgentRun(finishCtx, run, "completed", "", "", partial); failure != nil {
			return
		}
		stored, e := s.repo.WithContext(finishCtx).GetAgentRun(shop, run.ID)
		if e != nil {
			failure = e
			return
		}
		if stored.Status != "completed" {
			failure = context.Canceled
			return
		}
		success = true
		_ = emitRaw(types.Map{"type": "run_finished", "run_id": run.ID, "status": "completed"})
	}()
	return stream, run, nil
}

func (s *Service) RecoverAgentRuns(ctx context.Context) error {
	rows, err := s.repo.WithContext(ctx).ExpiredAgentRuns(time.Now())
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err = s.finishAgentRun(ctx, r, "failed", "RUN_INTERRUPTED", "执行租约到期或服务中断", r.PartialContent); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) RunAgentMaintenance(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		_ = s.RecoverAgentRuns(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func toolDuration(v types.AgentToolCall, now time.Time) int64 {
	since := v.CreatedAt
	if v.StartedAt != nil {
		since = *v.StartedAt
	}
	return now.Sub(since).Milliseconds()
}

func (s *Service) GetConversationSummary(ctx context.Context, shop, id uint) (types.Response, error) {
	tx := s.repo.WithContext(ctx)
	if _, err := tx.GetConversation(shop, id, false); err != nil {
		return types.Response{}, err
	}
	summary, err := tx.LatestConversationSummary(id)
	if err != nil {
		return types.Response{}, err
	}
	if summary == nil {
		return response(nil, nil)
	}
	return response(types.Map{"id": summary.ID, "version": summary.Version, "covered_until_seq": summary.CoveredUntilSeq, "method": summary.Method, "summary": rawJSON(summary.SummaryJSON), "created_at": summary.CreatedAt, "original_messages_preserved": true}, nil)
}
