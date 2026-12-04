package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"strconv"
)

func (s *Service) taskTools(shop uint) []inventory.Tool {
	return []inventory.Tool{
		{Name: "query_business_tasks", Label: "经营任务查询", Description: "只读查询本店持久化经营任务摘要，默认10项、最多20项。任务的行动执行仅为采购情景模拟；观察记录来自同期实际成交，不证明模拟产生实际效果。读取计划、审批、情景和反馈时继续查询get_business_task。", Parameters: toolSchema(`{"status":{"type":"string"},"page":{"type":"integer","minimum":1},"page_size":{"type":"integer","minimum":1,"maximum":20}}`), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Status string `json:"status"`
				Page   *int   `json:"page"`
				Size   *int   `json:"page_size"`
			}
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			q := types.Query{"status": {in.Status}, "page_size": {"10"}}
			if in.Page != nil {
				q["page"] = []string{strconv.Itoa(*in.Page)}
			}
			if in.Size != nil {
				if *in.Size < 1 || *in.Size > 20 {
					return toolInputError(bad("page_size支持1至20"))
				}
				q["page_size"] = []string{strconv.Itoa(*in.Size)}
			}
			return toolResult(s.ListBusinessTasks(ctx, shop, q))
		}},
		{Name: "get_business_task", Label: "任务计划、模拟与观测", Description: "按本店task_id查询最新目标、计划版本、假设方案、人工审批、模拟情景、最近20次观测及资金约束检查。simulation不修改库存/现金、不对外采购；假设毛利不是已实现毛利，真实同期成交不等于模拟效果。旧计划审批不可用于新参数；未知预算阻止审批与执行。工具只读，不批准、不运行、不改任务。", Parameters: toolSchema(`{"task_id":{"type":"integer","minimum":1}}`, "task_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				ID uint `json:"task_id"`
			}
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			if in.ID == 0 {
				return toolInputError(bad("task_id必填"))
			}
			return toolResult(s.GetBusinessTask(ctx, shop, in.ID))
		}},
	}
}
