package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"strconv"
)

func (s *Service) costTools(shop uint) []inventory.Tool {
	return []inventory.Tool{{Name: "get_inventory_cost", Label: "规格库存成本与来源", Description: "读取本店product_id当前各SKU的已知/未知库存件数、FIFO已知成本及完整库存成本（含未知时null）、本系统跟踪后的最近到货进价。可按sku_id查询。最近进价不代表全部现货成本，不是报价承诺或付款记录；旧现货成本不回填。涉及补货投入、成本或毛利建议时查询本工具，并结合get_profit_analysis、最新画像及在途采购。不能据此自动确定采购量或执行采购。", Parameters: toolSchema(`{"product_id":{"type":"integer","minimum":1},"sku_id":{"type":"integer","minimum":1}}`, "product_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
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
