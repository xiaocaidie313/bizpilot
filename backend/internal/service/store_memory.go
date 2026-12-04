package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

type activeAgentRunKey struct{}

func validMemoryType(v string) bool {
	return v == "goal" || v == "preference" || v == "audience" || v == "supplier_constraint" || v == "risk_preference"
}
func validateMemory(in *types.StoreMemoryInput) error {
	in.Type = strings.TrimSpace(in.Type)
	in.Key = strings.TrimSpace(in.Key)
	in.Value = strings.TrimSpace(in.Value)
	if !validMemoryType(in.Type) || in.Key == "" || utf8.RuneCountInString(in.Key) > 100 || in.Value == "" || utf8.RuneCountInString(in.Value) > 1000 || (in.Status != "candidate" && in.Status != "confirmed") {
		return bad("记忆类型、键、内容或状态无效；内容最多1000字")
	}
	if in.ExpiresAt != nil && !in.ExpiresAt.After(time.Now()) {
		return bad("新记忆到期时间必须在未来")
	}
	return nil
}
func (s *Service) ListStoreMemories(ctx context.Context, shop uint, q types.Query) (types.Response, error) {
	if err := checkQuery(q, "status", "type", "key", "page", "page_size"); err != nil {
		return types.Response{}, err
	}
	status := q.Query("status")
	if status != "" && status != "candidate" && status != "confirmed" && status != "rejected" && status != "superseded" {
		return types.Response{}, bad("记忆状态无效")
	}
	if q.Query("type") != "" && !validMemoryType(q.Query("type")) {
		return types.Response{}, bad("记忆类型无效")
	}
	opt, err := options(q, map[string]string{"id": "id"}, "id")
	if err != nil {
		return types.Response{}, err
	}
	rows, page, err := s.repo.WithContext(ctx).StoreMemories(shop, status, q.Query("type"), q.Query("key"), opt)
	return types.Response{Data: rows, Pagination: &page, Meta: types.Map{"memory_basis": "owner_confirmed_preferences_not_live_business_facts"}}, err
}
func (s *Service) GetStoreMemory(ctx context.Context, shop, id uint) (types.Response, error) {
	v, err := s.repo.WithContext(ctx).GetStoreMemory(shop, id)
	return response(v, err)
}
func createStoreMemory(tx *repo.Repository, shop uint, in types.StoreMemoryInput, conversation, message *uint) (types.StoreMemory, error) {
	v := types.StoreMemory{}
	if err := validateMemory(&in); err != nil {
		return v, err
	}
	if err := tx.LockProfileShop(shop); err != nil {
		return v, err
	}
	v = types.StoreMemory{ShopID: shop, Type: in.Type, Key: in.Key, Value: in.Value, Status: in.Status, Version: 1, ExpiresAt: in.ExpiresAt, SourceConversationID: conversation, SourceMessageID: message}
	if conversation != nil && message != nil {
		original, e := tx.GetConversationMessage(*conversation, *message)
		if e != nil {
			return v, e
		}
		decoded, e := decodeStoredMessage(original)
		if e != nil {
			return v, e
		}
		v.SourceExcerpt = clipped(decoded.Content, 1000)
	}
	if err := tx.CreateStoreMemory(&v); err != nil {
		return v, err
	}
	if in.Status == "confirmed" {
		if err := tx.SupersedeStoreMemories(shop, v.Type, v.Key, v.ID); err != nil {
			return v, err
		}
	}
	return v, nil
}
func (s *Service) CreateStoreMemory(ctx context.Context, shop uint, in types.StoreMemoryInput, m types.Mutation) (types.MutationResult, error) {
	if in.Status == "" {
		in.Status = "confirmed"
	}
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		v, e := createStoreMemory(tx, shop, in, nil, nil)
		return &v, e
	})
}
func (s *Service) PatchStoreMemory(ctx context.Context, shop, id uint, in types.StoreMemoryPatch, m types.Mutation) (types.MutationResult, error) {
	return s.mutate(ctx, m, func(tx *repo.Repository) (any, error) {
		if err := tx.LockProfileShop(shop); err != nil {
			return nil, err
		}
		v, err := tx.GetStoreMemory(shop, id)
		if err != nil {
			return nil, err
		}
		if v.Version != in.Version {
			return nil, conflict("MEMORY_VERSION_CONFLICT", "记忆已更新，请刷新")
		}
		if in.Status != "confirmed" && in.Status != "rejected" {
			return nil, bad("只能确认或拒绝记忆")
		}
		value := v.Value
		if in.Value != nil {
			value = strings.TrimSpace(*in.Value)
		}
		candidate := types.StoreMemoryInput{Type: v.Type, Key: v.Key, Value: value, Status: "confirmed", ExpiresAt: in.ExpiresAt}
		if err = validateMemory(&candidate); err != nil {
			return nil, err
		}
		if in.Status == "confirmed" {
			if err = tx.SupersedeStoreMemories(shop, v.Type, v.Key, v.ID); err != nil {
				return nil, err
			}
		}
		changes := map[string]any{"value": value, "status": in.Status, "expires_at": in.ExpiresAt, "version": v.Version + 1}
		if in.Value != nil {
			changes["source_conversation_id"] = nil
			changes["source_message_id"] = nil
			changes["source_excerpt"] = ""
		}
		err = tx.UpdateStoreMemory(&v, changes)
		return &v, err
	})
}
func (s *Service) DeleteStoreMemory(ctx context.Context, shop, id uint) (types.Response, error) {
	err := s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
		if e := tx.LockProfileShop(shop); e != nil {
			return e
		}
		v, e := tx.GetStoreMemory(shop, id)
		if e != nil {
			return e
		}
		return tx.UpdateStoreMemory(&v, map[string]any{"value": "", "source_excerpt": "", "status": "deleted", "version": v.Version + 1})
	})
	return response(types.Map{"id": id, "deleted": true}, err)
}
func (s *Service) memoryContext(ctx context.Context, shop uint) (string, error) {
	rows, err := s.repo.WithContext(ctx).ContextStoreMemories(shop)
	if err != nil {
		return "", err
	}
	confirmed := []types.Map{}
	obsolete := []types.Map{}
	now := time.Now()
	for _, v := range rows {
		if v.Status == "confirmed" && (v.ExpiresAt == nil || v.ExpiresAt.After(now)) {
			current := types.Map{"id": v.ID, "type": v.Type, "key": v.Key, "value": v.Value, "version": v.Version, "expires_at": v.ExpiresAt, "source_message_id": v.SourceMessageID}
			candidate, _ := json.Marshal(append(confirmed, current))
			if len(candidate) < s.contextBudget/5 {
				confirmed = append(confirmed, current)
			}
		} else {
			obsolete = append(obsolete, types.Map{"type": v.Type, "key": v.Key, "status": v.Status, "expired": v.ExpiresAt != nil && !v.ExpiresAt.After(now)})
		}
	}
	for len(obsolete) > 10 {
		obsolete = obsolete[:10]
	}
	raw, _ := json.Marshal(types.Map{"confirmed": confirmed, "obsolete": obsolete, "additional_memories_available_via_tool": true})
	return "\n当前店铺长期记忆清单：" + string(raw) + "\n仅confirmed且未到期的值可作为已确认偏好。候选、删除、被替代或过期的值不能用于当前决策。历史对话出现旧偏好不代表仍有效；当前清单优先。金额与可执行预算必须读取最新店铺画像，记忆不能覆盖资金硬约束。", nil
}
func (s *Service) memoryTools(shop, conversation uint) []inventory.Tool {
	return []inventory.Tool{
		{Name: "get_store_memories", Label: "已确认店铺记忆", Description: "查询当前店铺已确认且未到期的长期目标/偏好，支持type、key筛选。不是现货或实时资金；金额约束仍须get_store_profile。", Parameters: toolSchema(`{"type":{"type":"string"},"key":{"type":"string"}}`), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Type string `json:"type"`
				Key  string `json:"key"`
			}
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			return toolResult(s.ListStoreMemories(ctx, shop, types.Query{"status": {"confirmed"}, "type": {in.Type}, "key": {in.Key}, "page_size": {"50"}}))
		}},
		{Name: "propose_store_memory", Label: "提出待确认的店铺记忆", Description: "仅当用户明确要求记住长期偏好时，创建candidate，需店主在设置页确认后生效。不能自动确认/修改旧记忆，不能把库存销量或模型推断存为事实。type支持goal/preference/audience/supplier_constraint/risk_preference。", Parameters: toolSchema(`{"type":{"type":"string"},"key":{"type":"string","maxLength":100},"value":{"type":"string","maxLength":1000}}`, "type", "key", "value"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in types.StoreMemoryInput
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			if in.Status != "" || in.ExpiresAt != nil {
				return toolInputError(bad("模型不能设置记忆确认状态或到期时间"))
			}
			in.Status = "candidate"
			runID, ok := ctx.Value(activeAgentRunKey{}).(uint)
			if !ok {
				return toolInputError(bad("记忆候选需关联持久化运行"))
			}
			var result types.StoreMemory
			err := s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
				c, e := tx.GetConversation(shop, conversation, true)
				if e != nil {
					return e
				}
				r, e := tx.GetAgentRun(shop, runID)
				if e != nil {
					return e
				}
				if c.ActiveRunID == nil || *c.ActiveRunID != runID || r.Status != "running" {
					return context.Canceled
				}
				result, e = createStoreMemory(tx, shop, in, &conversation, &r.UserMessageID)
				return e
			})
			return toolResult(types.Response{Data: result, Meta: types.Map{"requires_owner_confirmation": true}}, err)
		}},
	}
}
