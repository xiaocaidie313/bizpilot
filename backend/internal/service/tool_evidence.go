package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

func evidencePointer(value any, path string) (any, error) {
	if path == "" {
		return value, nil
	}
	if !strings.HasPrefix(path, "/") || len(path) > 512 {
		return nil, bad("path需为JSON Pointer，例如/data/products/0")
	}
	for _, part := range strings.Split(path[1:], "/") {
		for i := 0; i < len(part); i++ {
			if part[i] == '~' {
				if i+1 >= len(part) || (part[i+1] != '0' && part[i+1] != '1') {
					return nil, bad("JSON Pointer转义无效")
				}
				i++
			}
		}
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch node := value.(type) {
		case map[string]any:
			var ok bool
			value, ok = node[part]
			if !ok {
				return nil, missing()
			}
		case []any:
			index, e := strconv.Atoi(part)
			if e != nil || index < 0 || index >= len(node) {
				return nil, missing()
			}
			value = node[index]
		default:
			return nil, missing()
		}
	}
	return value, nil
}
func evidencePath(path, key string) string {
	return path + "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
}
func evidencePreview(value any, path string) any {
	switch x := value.(type) {
	case map[string]any:
		keys := []string{}
		for key := range x {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		return types.Map{"type": "object", "path": path, "keys": keys}
	case []any:
		return types.Map{"type": "array", "path": path, "total": len(x)}
	case string:
		if utf8.RuneCountInString(x) > 120 {
			runes := []rune(x)
			return types.Map{"type": "string", "path": path, "length": len(runes), "preview": string(runes[:120]), "truncated": true}
		}
	}
	return value
}
func (s *Service) toolEvidenceTool(shop, conversation uint) inventory.Tool {
	return inventory.Tool{Name: "get_tool_evidence", Label: "按需读取原始工具依据", Description: "只读本会话已保存工具结果。run_id省略表示本轮；tool_call_id为结果的_model_projection.tool_call_id。path为JSON Pointer，空路径查看字段索引，再按路径读取具体依据。数组每页最多5项，长文本每页最多2000字；offset用于续读。原始JSON保留，预览截断不等于无风险；不能读取其他店铺或会话。", Parameters: toolSchema(`{"run_id":{"type":"integer","minimum":1},"tool_call_id":{"type":"string","maxLength":200},"path":{"type":"string","maxLength":512},"offset":{"type":"integer","minimum":0},"limit":{"type":"integer","minimum":1,"maximum":2000}}`, "tool_call_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		var in struct {
			RunID  uint   `json:"run_id"`
			CallID string `json:"tool_call_id"`
			Path   string `json:"path"`
			Offset int    `json:"offset"`
			Limit  *int   `json:"limit"`
		}
		if e := decodeToolInput(raw, &in); e != nil {
			return toolInputError(e)
		}
		if in.RunID == 0 {
			in.RunID, _ = ctx.Value(activeAgentRunKey{}).(uint)
		}
		if in.RunID == 0 || in.CallID == "" || len(in.CallID) > 200 || in.Offset < 0 || in.Limit != nil && (*in.Limit < 1 || *in.Limit > 2000) {
			return toolInputError(bad("请指定本会话运行与工具调用，offset非负，limit为1至2000"))
		}
		limit := 500
		if in.Limit != nil {
			limit = *in.Limit
		}
		tx := s.repo.WithContext(ctx)
		run, e := tx.GetAgentRun(shop, in.RunID)
		if e != nil {
			return toolResult(types.Response{}, e)
		}
		if run.ConversationID != conversation {
			return toolResult(types.Response{}, missing())
		}
		call, e := tx.GetAgentToolCall(run.ID, in.CallID)
		if e != nil {
			return toolResult(types.Response{}, e)
		}
		if call.Status != "success" && call.Status != "error" {
			return toolInputError(bad("该工具尚未完成，暂无可读取结果"))
		}
		var value any
		decoder := json.NewDecoder(strings.NewReader(call.ResultJSON))
		decoder.UseNumber()
		if e = decoder.Decode(&value); e != nil {
			return toolInputError(bad("原始工具结果无法解析"))
		}
		value, e = evidencePointer(value, in.Path)
		if e != nil {
			return toolResult(types.Response{}, e)
		}
		meta := types.Map{"run_id": run.ID, "tool_call_id": call.ProviderCallID, "tool": call.Name, "path": in.Path, "historical_snapshot": true, "offset": in.Offset, "next_offset": nil}
		var data any
		switch node := value.(type) {
		case map[string]any:
			keys := []string{}
			for key := range node {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			start := min(in.Offset, len(keys))
			end := min(start+20, len(keys))
			fields := []types.Map{}
			for _, key := range keys[start:end] {
				path := evidencePath(in.Path, key)
				fields = append(fields, types.Map{"key": key, "path": path, "value": evidencePreview(node[key], path)})
			}
			data = fields
			meta["view"] = "object_fields"
			meta["total"] = len(keys)
			if end < len(keys) {
				meta["next_offset"] = end
			}
		case []any:
			start := min(in.Offset, len(node))
			end := min(start+min(limit, 5), len(node))
			rows := []any{}
			for i := start; i < end; i++ {
				rows = append(rows, evidencePreview(node[i], evidencePath(in.Path, strconv.Itoa(i))))
			}
			data = rows
			meta["view"] = "array_items"
			meta["total"] = len(node)
			if end < len(node) {
				meta["next_offset"] = end
			}
		case string:
			runes := []rune(node)
			start := min(in.Offset, len(runes))
			end := min(start+limit, len(runes))
			data = string(runes[start:end])
			meta["view"] = "text"
			meta["total"] = len(runes)
			if end < len(runes) {
				meta["next_offset"] = end
			}
		default:
			data = node
			meta["view"] = "scalar"
		}
		return toolResult(types.Response{Data: data, Meta: meta}, nil)
	}}
}
