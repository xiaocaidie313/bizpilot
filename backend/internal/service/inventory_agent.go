package service

import (
	"bizpilot/agent/inventory"
	"bizpilot/internal/types"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
)

type inventoryModelSource interface{ InventoryModel() model.BaseChatModel }
type agentPacket struct {
	data json.RawMessage
	err  error
}
type inventoryStream struct {
	ctx    context.Context
	cancel context.CancelFunc
	events <-chan agentPacket
}

func (s *inventoryStream) Close() error { s.cancel(); return nil }
func (s *inventoryStream) Next() (json.RawMessage, error) {
	select {
	case packet, ok := <-s.events:
		if !ok {
			return nil, io.EOF
		}
		return packet.data, packet.err
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	}
}

func (s *Service) openInventoryStream(parent context.Context, shop uint, in types.ShopChatInput) (types.ChatStream, error) {
	source, ok := s.chat.(inventoryModelSource)
	if !ok || source.InventoryModel() == nil {
		return nil, chatUnavailable()
	}
	ctx, cancel := context.WithCancel(parent)
	packets := make(chan agentPacket)
	messages := make([]*schema.Message, 0, len(in.Messages))
	for _, message := range in.Messages {
		messages = append(messages, &schema.Message{Role: schema.RoleType(message.Role), Content: message.Content})
	}
	var investigation *inventory.Investigation
	if signal := in.Context.InventorySignal; signal != nil {
		investigation = &inventory.Investigation{ProductID: signal.ProductID, Kind: string(signal.Kind), Threshold: *signal.Threshold}
	}
	go func() {
		defer close(packets)
		emit := func(event inventory.Event) error {
			raw, err := json.Marshal(event)
			if err != nil {
				return err
			}
			select {
			case packets <- agentPacket{data: raw}:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		err := inventory.Run(ctx, source.InventoryModel(), inventory.Request{Messages: messages, Page: in.Context.Module, Path: in.Context.Path, MaxTokens: in.MaxTokens, Temperature: in.Temperature, Investigation: investigation}, s.inventoryTools(shop), emit)
		if err != nil {
			err = &inventory.ExecutionError{Cause: err}
			select {
			case packets <- agentPacket{err: err}:
			case <-ctx.Done():
			}
		}
	}()
	return &inventoryStream{ctx: ctx, cancel: cancel, events: packets}, nil
}

func toolSchema(properties string, required ...string) *jsonschema.Schema {
	var schema jsonschema.Schema
	if err := json.Unmarshal([]byte(`{"type":"object","additionalProperties":false,"properties":`+properties+`}`), &schema); err != nil {
		panic(err)
	}
	schema.Required = required
	return &schema
}
func decodeToolInput(raw json.RawMessage, target any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return bad("工具参数必须是 JSON 对象")
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return bad("工具参数格式错误或包含未支持字段")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return bad("工具参数只能包含一个 JSON 对象")
	}
	return nil
}
func toolResult(response types.Response, err error) (json.RawMessage, error) {
	if err != nil {
		var business *types.BusinessError
		if errors.As(err, &business) {
			return nil, &inventory.ToolError{Code: business.Code, Message: business.Message}
		}
		return nil, &inventory.ToolError{Code: "TOOL_QUERY_FAILED", Message: "业务数据暂时无法查询"}
	}
	if response.Meta == nil {
		response.Meta = types.Map{}
	}
	if _, exists := response.Meta["generated_at"]; !exists {
		response.Meta["generated_at"] = time.Now()
	}
	return json.Marshal(response)
}
func toolInputError(err error) (json.RawMessage, error) { return toolResult(types.Response{}, err) }

// shop is captured from the validated route. Model arguments cannot select
// another shop, write business data, or submit arbitrary SQL.
func (s *Service) inventoryTools(shop uint) []inventory.Tool {
	return append([]inventory.Tool{
		{Name: "get_store_profile", Label: "服装店画像与经营约束", Description: "读取本店最新目标客群、主营服装品类、风格、经营目标及店主填写的现金和试错约束。涉及选品、补货优先级、预算或经营建议前必须查询。金额为人民币分，null/空白为未知，0为明确零；规划可用额和试错上限只是人工声明推导值，不是实时账本或采购授权。", Parameters: toolSchema(`{}`), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct{}
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			return toolResult(s.GetStoreProfile(ctx, shop, types.Query{}))
		}},
		{Name: "get_inventory_summary", Label: "库存概况", Description: "查询本店商品数、库存总量、缺货和低库存商品数。低库存为 0 < stock <= stock_lte，缺货单独计数；默认阈值10。", Parameters: toolSchema(`{"stock_lte":{"type":"integer","minimum":0,"maximum":1000000000}}`), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				StockLTE *int64 `json:"stock_lte"`
			}
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			q := types.Query{}
			if in.StockLTE != nil {
				q["stock_lte"] = []string{strconv.FormatInt(*in.StockLTE, 10)}
			}
			return toolResult(s.InventorySummary(ctx, shop, q))
		}},
		{Name: "query_products", Label: "商品库存查询", Description: "按关键词或库存上限查询本店商品。stock_lte包含零库存。结果分页，默认每页20，最多100；按库存升序排列。", Parameters: toolSchema(`{"keyword":{"type":"string"},"stock_lte":{"type":"integer","minimum":0},"page":{"type":"integer","minimum":1},"page_size":{"type":"integer","minimum":1,"maximum":100}}`), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Keyword  string `json:"keyword"`
				StockLTE *int64 `json:"stock_lte"`
				Page     *int   `json:"page"`
				PageSize *int   `json:"page_size"`
			}
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			q := types.Query{"keyword": {in.Keyword}, "sort": {"stock"}, "order": {"asc"}}
			if in.StockLTE != nil {
				q["stock_lte"] = []string{strconv.FormatInt(*in.StockLTE, 10)}
			}
			if in.Page != nil {
				q["page"] = []string{strconv.Itoa(*in.Page)}
			}
			if in.PageSize != nil {
				q["page_size"] = []string{strconv.Itoa(*in.PageSize)}
			}
			return toolResult(s.ListProducts(ctx, shop, q))
		}},
		{Name: "get_product", Label: "商品详情与规格库存", Description: "按商品编号读取本店款式名称、统一售价、整款库存、已建档SKU颜色尺码及库存、sku_stock_summary。has_variants=false表示未跟踪规格；skus只覆盖已建档规格，不能据此声称未建档尺码缺货或尺码齐全。partial_out_of_stock表示部分已建档规格为零，all_out_of_stock表示所有已建档规格为零。", Parameters: toolSchema(`{"product_id":{"type":"integer","minimum":1}}`, "product_id"), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				ProductID uint `json:"product_id"`
			}
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			if in.ProductID == 0 {
				return toolInputError(bad("product_id 必须是正整数"))
			}
			return toolResult(s.GetProduct(ctx, shop, in.ProductID))
		}},
		{Name: "get_product_sales_rankings", Label: "商品销量排名", Description: "查询本店已成交商品销量排名，按销量降序，最多100项；不是逐商品全量销量。时间默认最近7天（含今天截至查询时刻），Asia/Shanghai，范围[start_at,end_at)，响应meta返回实际时间与金额口径。", Parameters: toolSchema(`{"start_at":{"type":"string","description":"带时区的RFC3339开始时间"},"end_at":{"type":"string","description":"带时区的RFC3339截止时间，不包含该时刻"},"limit":{"type":"integer","minimum":1,"maximum":100}}`), Query: func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			var in struct {
				Start string `json:"start_at"`
				End   string `json:"end_at"`
				Limit *int   `json:"limit"`
			}
			if err := decodeToolInput(raw, &in); err != nil {
				return toolInputError(err)
			}
			q := types.Query{"sort": {"quantity"}, "order": {"desc"}, "timezone": {"Asia/Shanghai"}}
			if in.Start != "" {
				q["start_at"] = []string{in.Start}
			}
			if in.End != "" {
				q["end_at"] = []string{in.End}
			}
			if in.Limit != nil {
				q["limit"] = []string{strconv.Itoa(*in.Limit)}
			}
			return toolResult(s.ProductRankings(ctx, shop, q))
		}},
	}, append(append(append(s.purchaseTools(shop), s.metricTools(shop)...), s.taskTools(shop)...), s.radarTools(shop)...)...)
}
