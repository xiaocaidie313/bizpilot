package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"github.com/cloudwego/eino/schema"
	"strconv"
)

type historyExcerpt struct {
	MessageID uint   `json:"message_id"`
	Seq       int64  `json:"seq"`
	Role      string `json:"role"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}
type historyEvidence struct {
	MessageID uint   `json:"message_id"`
	RunID     uint   `json:"run_id"`
	CallID    string `json:"call_id"`
	Tool      string `json:"tool"`
}
type historySummary struct {
	Statements []historyExcerpt  `json:"statements"`
	Evidence   []historyEvidence `json:"evidence"`
	Omitted    int               `json:"omitted_entries"`
	Caution    string            `json:"caution"`
}

func estimateMessages(rows []*schema.Message) int { raw, _ := json.Marshal(rows); return len(raw) }
func toolDefinitionSize(tools []inventory.Tool) int {
	n := 0
	for _, t := range tools {
		raw, _ := json.Marshal(types.Map{"name": t.Name, "description": t.Description, "parameters": t.Parameters})
		n += len(raw) + 64
	}
	return n
}
func decodeStoredMessage(v types.ConversationMessage) (*schema.Message, error) {
	var m schema.Message
	if err := json.Unmarshal([]byte(v.ContentJSON), &m); err != nil {
		return nil, bad("历史消息损坏，不能恢复上下文")
	}
	if m.Role == schema.Assistant && (inventory.HasToolProtocol(m.Content) || m.ResponseMeta != nil && m.ResponseMeta.FinishReason == "length") {
		m.Content = "上次助手输出的工具标记或参数未完整提交，不能视为保存或执行成功；如需确认，须读取真实工具记录。"
		m.ToolCalls = nil
	}
	if m.Extra == nil {
		m.Extra = map[string]any{}
	}
	m.Extra["source_message_id"] = v.ID
	return &m, nil
}

func (s *Service) buildConversationContext(ctx context.Context, run types.AgentRun, page types.ChatContext) ([]*schema.Message, string, int, error) {
	tx := s.repo.WithContext(ctx)
	var old *types.ConversationSummary
	var rows []types.ConversationMessage
	var current types.ConversationMessage
	err := tx.ReadSnapshot(func(tx *repo.Repository) error {
		var e error
		old, e = tx.LatestConversationSummary(run.ConversationID)
		if e != nil {
			return e
		}
		after := int64(0)
		if old != nil {
			after = old.CoveredUntilSeq
		}
		rows, e = tx.CompletedConversationMessages(run.ConversationID, after)
		if e != nil {
			return e
		}
		current, e = tx.GetConversationMessage(run.ConversationID, run.UserMessageID)
		return e
	})
	if err != nil {
		return nil, "", 0, err
	}
	user, err := decodeStoredMessage(current)
	if err != nil {
		return nil, "", 0, err
	}
	tools := s.conversationTools(run.ShopID, run.ConversationID)
	rawPage, _ := json.Marshal(page)
	pageText := "本轮页面快照（用户明确指定对象优先；字段用于定位，不是业务事实；simulation为店主当前表单假设，不是库存、报价、预算或审批凭据）：" + string(rawPage)
	memoryText, e := s.memoryContext(ctx, run.ShopID)
	if e != nil {
		return nil, "", 0, e
	}
	pageText += memoryText
	decisionText, e := s.recentDecisionContext(ctx, run.ShopID)
	if e != nil {
		return nil, "", 0, e
	}
	pageText += decisionText

	request := inventory.Request{Page: page.Module, Path: page.Path, Trace: true, OpportunityID: page.SelectedOpportunityID}
	if page.InventorySignal != nil {
		v := page.InventorySignal
		request.Investigation = &inventory.Investigation{ProductID: v.ProductID, Kind: string(v.Kind), Threshold: *v.Threshold}
	}
	contextSize := func(text string, messages []*schema.Message) int {
		r := request
		r.ContextText = text
		system := schema.SystemMessage(inventory.Instructions(r, tools))
		all := append([]*schema.Message{system}, messages...)
		return estimateMessages(all)
	}
	// Leave room for this run's live tool results before the next model request.
	// Measure serialized system content, including escaped summary JSON, rather
	// than counting raw text whose quotes/newlines change the wire size.
	toolReserve := min(16384, s.contextBudget/4)
	fixedReserve := toolDefinitionSize(tools) + 4096 + toolReserve + 256
	available := s.contextBudget - fixedReserve
	if available < 1000 || contextSize(pageText, []*schema.Message{user}) > available {
		return nil, "", 0, conflict("CONTEXT_INPUT_TOO_LARGE", "本轮消息或店铺上下文超过配置预算，请缩短问题")
	}
	// Group by user boundaries; a retried successful run reuses its original user
	// message. Whole tool-call/response groups are kept or summarized together.
	turns := [][]types.ConversationMessage{}
	for _, m := range rows {
		if m.Role == "user" || len(turns) == 0 {
			turns = append(turns, []types.ConversationMessage{})
		}
		turns[len(turns)-1] = append(turns[len(turns)-1], m)
	}
	summary := historySummary{Statements: []historyExcerpt{}, Evidence: []historyEvidence{}, Caution: "以下是可追溯的历史摘录。用户陈述不是已核验事实，旧助手结论不是当前业务证据；未解决的问题或金额以原始消息为准。需要细节时调用get_conversation_history；现货与资金约束需重新查询。"}
	if old != nil {
		if err = json.Unmarshal([]byte(old.SummaryJSON), &summary); err != nil {
			return nil, "", 0, bad("会话摘要损坏")
		}
	}
	flatten := func(start int) ([]*schema.Message, error) {
		out := []*schema.Message{}
		for _, turn := range turns[start:] {
			for _, v := range turn {
				m, e := decodeStoredMessage(v)
				if e != nil {
					return nil, e
				}
				out = append(out, m)
			}
		}
		return append(out, user), nil
	}
	start := 0
	var messages []*schema.Message
	var summaryJSON []byte
	for {
		messages, err = flatten(start)
		if err != nil {
			return nil, "", 0, err
		}
		summaryJSON, _ = json.Marshal(summary)
		text := pageText
		if old != nil || start > 0 {
			text += "\n历史摘要（原始消息保留，摘录可能截断）：" + string(summaryJSON)
		}
		if contextSize(text, messages) <= available {
			break
		}
		if start >= len(turns) {
			return nil, "", 0, conflict("CONTEXT_BUDGET_EXCEEDED", "恢复后的上下文超过预算，请开始新会话")
		}
		for _, v := range turns[start] {
			m, e := decodeStoredMessage(v)
			if e != nil {
				return nil, "", 0, e
			}
			if m.Role == schema.User || (m.Role == schema.Assistant && len(m.ToolCalls) == 0) {
				excerpt := clipped(m.Content, 300)
				summary.Statements = append(summary.Statements, historyExcerpt{MessageID: v.ID, Seq: v.Seq, Role: string(m.Role), Text: excerpt, Truncated: excerpt != m.Content})
			}
			for _, c := range m.ToolCalls {
				summary.Evidence = append(summary.Evidence, historyEvidence{MessageID: v.ID, RunID: v.RunID, CallID: c.ID, Tool: c.Function.Name})
			}
		}
		start++
		// Preserve opening goals and recent excerpts, disclose all omissions; source
		// messages remain searchable rather than silently being replaced with facts.
		for {
			raw, _ := json.Marshal(summary)
			if len(raw) <= available/4 {
				break
			}
			if len(summary.Statements) > 4 {
				summary.Statements = append(summary.Statements[:2], summary.Statements[3:]...)
				summary.Omitted++
				continue
			}
			if len(summary.Evidence) > 2 {
				summary.Evidence = append(summary.Evidence[:1], summary.Evidence[2:]...)
				summary.Omitted++
				continue
			}
			break
		}
	}
	if start > 0 {
		covered := turns[start-1][len(turns[start-1])-1].Seq
		version := uint(1)
		if old != nil {
			version = old.Version + 1
		}
		value := types.ConversationSummary{ConversationID: run.ConversationID, Version: version, CoveredUntilSeq: covered, SummaryJSON: string(summaryJSON), Method: "budgeted_extractive_v1"}
		err = tx.Transaction(func(tx *repo.Repository) error {
			c, e := tx.GetConversation(run.ShopID, run.ConversationID, true)
			if e != nil {
				return e
			}
			if c.ActiveRunID == nil || *c.ActiveRunID != run.ID {
				return context.Canceled
			}
			latest, e := tx.LatestConversationSummary(c.ID)
			if e != nil {
				return e
			}
			if (latest == nil) != (old == nil) || (latest != nil && old != nil && latest.Version != old.Version) {
				return conflict("SUMMARY_VERSION_CONFLICT", "摘要版本变化，请重试")
			}
			return tx.CreateConversationSummary(&value)
		})
		if err != nil {
			return nil, "", 0, err
		}
	}
	text := pageText
	if old != nil || start > 0 {
		text += "\n历史摘要（原始消息保留，摘录可能截断）：" + string(summaryJSON)
	}
	return messages, text, fixedReserve + contextSize(text, messages), nil
}

func (s *Service) conversationTools(shop, conversation uint) []inventory.Tool {
	tools := append(append(s.inventoryTools(shop), s.memoryTools(shop, conversation)...), s.analysisTools(shop)...)
	tools = append(tools, s.decisionTools(shop, conversation)...)
	tools = append(tools, s.opportunityInvestigationTools(shop)...)
	tools = append(tools, s.costTools(shop)...)
	tools = append(tools, s.toolEvidenceTool(shop, conversation))
	return append(tools, inventory.Tool{Name: "get_conversation_history", Label: "读取本会话原始依据", Description: "按本会话消息编号读取完整原文，或按关键词检索历史消息。用于核对摘要中message_id、旧结论及工具依据；历史指标不代表当前库存。不能指定其他店铺或会话。", Parameters: toolSchema(`{"message_id":{"type":"integer","minimum":1},"keyword":{"type":"string","maxLength":100},"limit":{"type":"integer","minimum":1,"maximum":20}}`), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		var in struct {
			ID      uint   `json:"message_id"`
			Keyword string `json:"keyword"`
			Limit   *int   `json:"limit"`
		}
		if err := decodeToolInput(raw, &in); err != nil {
			return toolInputError(err)
		}
		limit := 10
		if in.Limit != nil {
			limit = *in.Limit
		}
		if limit < 1 || limit > 20 || len([]rune(in.Keyword)) > 100 {
			return toolInputError(bad("历史查询最多20条，关键词最多100字"))
		}
		tx := s.repo.WithContext(ctx)
		if _, err := tx.GetConversation(shop, conversation, false); err != nil {
			return toolResult(types.Response{}, err)
		}
		if in.ID > 0 {
			m, err := tx.GetConversationMessage(conversation, in.ID)
			return toolResult(types.Response{Data: messageView(m)}, err)
		}
		rows, err := tx.SearchConversationMessages(conversation, in.Keyword, limit)
		out := []types.ConversationMessageView{}
		for _, m := range rows {
			out = append(out, messageView(m))
		}
		return toolResult(types.Response{Data: out, Meta: types.Map{"conversation_id": strconv.FormatUint(uint64(conversation), 10), "historical_snapshot": true}}, err)
	}})
}
