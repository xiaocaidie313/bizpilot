package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"strconv"
)

func (s *Service) costTools(shop uint) []inventory.Tool {
	return []inventory.Tool{{Name: "get_inventory_cost", Label: "规格库存成本与来源", Description: "只读本店商品或SKU的FIFO已知/未知库存量、成本和加权成本；未知为null。历史成本不代表当前报价、付款或采购授权。成本/毛利决策前查询本工具及get_profit_analysis，再核对最新报价和在途；不得据此执行采购。", Parameters: toolSchema(`{"product_id":{"type":"integer","minimum":1},"sku_id":{"type":"integer","minimum":1}}`, "product_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		var in struct {
			ProductID uint  `json:"product_id"`
			SKUID     *uint `json:"sku_id"`
		}
		if err := decodeToolInput(raw, &in); err != nil {
			return toolInputError(err)
		}
		if in.ProductID == 0 || in.SKUID != nil && *in.SKUID == 0 {
			return toolInputError(bad("商品/规格编号无效"))
		}
		q := types.Query{}
		if in.SKUID != nil {
			q["sku_id"] = []string{strconv.FormatUint(uint64(*in.SKUID), 10)}
		}
		return toolResult(s.InventoryCost(ctx, shop, in.ProductID, q))
	}}}
}
