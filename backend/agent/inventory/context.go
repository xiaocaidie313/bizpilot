package inventory

import (
	"bytes"
	"encoding/json"
	"github.com/cloudwego/eino/schema"
	"strconv"
	"strings"
	"unicode/utf8"
)

func messageBytes(input []*schema.Message) int { raw, _ := json.Marshal(input); return len(raw) }

// Work on copies: audit events and stored conversation messages keep their full
// original contents. Tool-call/response groups in the current turn stay intact.
func compactModelInput(input []*schema.Message, budget int, runID uint) ([]*schema.Message, bool, error) {
	if budget <= 0 || messageBytes(input) <= budget {
		return input, false, nil
	}
	out := make([]*schema.Message, len(input))
	for i, m := range input {
		if m != nil {
			copy := *m
			out[i] = &copy
		}
	}
	lastUser := -1
	for i, m := range out {
		if m != nil && m.Role == schema.User {
			lastUser = i
		}
	}
	if lastUser > 0 {
		kept := []*schema.Message{}
		excerpts := []map[string]any{}
		omitted := 0
		for _, m := range out[:lastUser] {
			if m == nil {
				continue
			}
			if m.Role == schema.System {
				kept = append(kept, m)
				continue
			}
			omitted++
			if m.Role == schema.User || m.Role == schema.Assistant && len(m.ToolCalls) == 0 {
				runes := []rune(m.Content)
				text := m.Content
				if len(runes) > 250 {
					text = string(runes[:250])
				}
				excerpts = append(excerpts, map[string]any{"message_id": m.Extra["source_message_id"], "role": m.Role, "text": text, "truncated": text != m.Content})
			}
		}
		if len(excerpts) > 5 {
			excerpts = append(excerpts[:2], excerpts[len(excerpts)-3:]...)
		}
		if omitted > 0 {
			raw, _ := json.Marshal(map[string]any{"historical_excerpts": excerpts, "omitted_messages": omitted})
			kept = append(kept, schema.SystemMessage("为本轮经营依据腾出空间，先前完整对话已从本次请求中折叠；以下是历史摘录，可能截断，不代表当前事实。用户早先约束未明确时，用get_conversation_history按message_id核对，原始记录没有删除。"+string(raw)))
		}
		out = append(kept, out[lastUser:]...)
	}
	if messageBytes(out) <= budget {
		return out, true, nil
	}
	// Progressively project large tool results. Risks, missing fields, and all
	// explicit counter-evidence are retained even when other lists are shortened.
	originals := map[int]string{}
	for i, m := range out {
		if m != nil && m.Role == schema.Tool {
			originals[i] = m.Content
		}
	}
	for _, limits := range [][2]int{{6, 600}, {3, 240}, {1, 100}} {
		for i, m := range out {
			if m == nil || m.Role != schema.Tool || len(m.Content) < 768 {
				continue
			}
			projected := projectToolContent(originals[i], m.ToolCallID, runID, limits[0], limits[1])
			if len(projected) < len(m.Content) {
				copy := *m
				copy.Content = projected
				out[i] = &copy
			}
		}
		if messageBytes(out) <= budget {
			return out, true, nil
		}
	}
	return nil, true, ErrContextBudget
}

func pointerPart(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}
func projectToolContent(content, callID string, runID uint, arrayLimit, stringLimit int) string {
	var value any
	decoder := json.NewDecoder(strings.NewReader(content))
	decoder.UseNumber()
	if decoder.Decode(&value) != nil {
		return content
	}
	omitted := []string{}
	omittedCount := 0
	mark := func(path string) {
		omittedCount++
		if len(omitted) < 24 {
			omitted = append(omitted, path)
		}
	}
	protected := map[string]bool{"risks": true, "missing_fields": true, "missing_metrics": true, "checks": true, "assessment_reasons": true, "stop_conditions": true}
	var visit func(any, string, bool) any
	visit = func(v any, path string, critical bool) any {
		switch x := v.(type) {
		case map[string]any:
			out := map[string]any{}
			if x["kind"] == "counter" {
				critical = true
			}
			for k, item := range x {
				if k == "_model_projection" {
					continue
				}
				out[k] = visit(item, path+"/"+pointerPart(k), critical || protected[k])
			}
			return out
		case []any:
			out := []any{}
			for i, item := range x {
				counter := false
				if row, ok := item.(map[string]any); ok {
					counter = row["kind"] == "counter"
				}
				if critical || i < arrayLimit || counter {
					out = append(out, visit(item, path+"/"+strconv.Itoa(i), critical || counter))
				} else {
					mark(path + "/" + strconv.Itoa(i))
				}
			}
			return out
		case string:
			if !critical && utf8.RuneCountInString(x) > stringLimit {
				runes := []rune(x)
				mark(path)
				return string(runes[:stringLimit])
			}
			return x
		default:
			return v
		}
	}
	projected := visit(value, "", false)
	if omittedCount == 0 {
		return content
	}
	meta := map[string]any{"truncated": true, "omitted_paths": omitted, "omitted_path_count": omittedCount, "tool_call_id": callID, "run_id": runID, "original_bytes": len(content), "read_more": "get_tool_evidence：用run_id、tool_call_id和JSON Pointer path按需读取原始依据；省略不代表不存在，不可凭预览排除风险"}
	var envelope map[string]any
	if root, ok := projected.(map[string]any); ok {
		envelope = root
	} else {
		envelope = map[string]any{"data": projected}
	}
	envelope["_model_projection"] = meta
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(envelope) != nil {
		return content
	}
	return strings.TrimSpace(buf.String())
}
