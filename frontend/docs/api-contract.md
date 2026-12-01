# 前端 RESTful 接入说明

业务路径来自《BizPilot-Agent接入前RESTful接口清单》，请求及响应字段以 [后端 OpenAPI](../../backend/openapi.json) 和 `backend/internal/http` 实现为准。2026-11-29 已使用独立 PostgreSQL 数据库完成真实前后端联调，覆盖页面写入、统计和文件任务；详见 [联调记录](integration-2026-11-29.md)。

## 启动和连接

```powershell
cd C:\Users\Liam\Desktop\BizPilot\frontend
npm install
npm run dev
```

- 默认接口根地址 `/api/v1`，店铺 ID `1`。
- Vite 开发 / 预览代理将 `/api` 转发到 `http://127.0.0.1:8080`。复制 `.env.example` 为 `.env.local`，可修改 `VITE_API_PROXY_TARGET`，之后重启 Vite。
- 「工作区设置」可修改接口根地址和店铺 ID，也可分页选择店铺。浏览器保存连接配置；切换店铺会取消旧读取请求并重新挂载业务页面，避免旧店铺数据覆盖新店铺数据。
- 完整 HTTP / HTTPS 接口地址也可使用，跨域配置由相应服务负责。本次没有新增登录或虚构 Token。
- 健康检查成功仅代表 HTTP 服务可达。如果健康检查 200、店铺列表却返回 404，请确认端口上运行的是包含业务路由的最新后端服务。

## 请求与响应

实现位置：`src/api/client.ts`、`src/api/business.ts`、`src/api/types.ts`。

- 统一响应 `{ data, meta?, pagination? }`。健康检查沿用 `{ "message": "OK" }`。
- 店铺、商品、客户、订单、库存记录、评价、退款和导入任务列表使用分页，分页必须提供 `page/page_size/total`。趋势和排名使用 data 数组。
- 单对象读取时，接口层合并顶层 meta 与 data，供页面展示实际时间范围、生成时间和统计口径。数组内容不会被补成虚构数据。
- 响应支持 snake_case，也兼容 Go 默认字段名的规范化；不会把金额缺失值转成零。
- 超时为 20 秒。切换路由、筛选或店铺时取消过期查询。写请求不自动重试。
- 统一解析 `error.code/message/request_id`；表单失败后保留输入。HTTP 204 只作为 DELETE 成功，创建 / 查询 / 更新接口返回空响应会提示无法确认结果。

## 金额与统计

所有金额字段均为人民币整数分，页面按元显示。输入金额按十进制拆分转为分，最多两位小数。

概览实际响应：

```json
{
  "data": {
    "current": {
      "sales_amount": 128800,
      "order_count": 8,
      "customer_count": 6,
      "average_order_value": 16100,
      "has_data": true
    },
    "previous": {
      "sales_amount": 100000,
      "order_count": 5,
      "customer_count": 4,
      "average_order_value": 20000,
      "has_data": true
    },
    "comparison": {
      "sales_amount": { "growth_rate": 28.8, "unit": "percent", "reason": null }
    },
    "refund_amount": 1000,
    "net_sales_amount": 127800
  },
  "meta": {
    "currency": "CNY",
    "money_unit": "cent",
    "start_at": "2026-11-22T00:00:00+08:00",
    "end_at": "2026-11-29T00:00:00+08:00",
    "timezone": "Asia/Shanghai",
    "generated_at": "2026-11-28T20:00:00+08:00",
    "sales_basis": "按 completed_at 归属成交，含后续退款订单的原始成交额"
  }
}
```

`comparison.{metric}.growth_rate` 已经是百分数：28.8 显示 28.8%，不能再次乘 100。上期为零时为 null。客户复购率 `repeat_purchase_rate` 同样是百分数。无成交订单时客单价为 null，以「—」显示，真实零值显示为零。

前端按 Asia/Shanghai 将包含结束当天的日期选择转换为 `[start_at,end_at)`；例如结束 11 月 28 日，传递 11 月 29 日零点。对比参数为 `compare=previous_period`，趋势聚合为 `group_by=day/week/month`。

| 统计接口            | 关键字段                                                                                                   |
| ------------------- | ---------------------------------------------------------------------------------------------------------- |
| sales-trend         | `bucket_start, sales_amount, order_count, has_data`                                                        |
| product-rankings    | `product_id, product_title, quantity, sales_amount, order_count`                                           |
| inventory-summary   | `product_count, stock_quantity, out_of_stock_count, low_stock_count, stock_lte`                            |
| customer-summary    | `new_customer_count, returning_customer_count, repeat_customer_count, repeat_purchase_rate`；口径位于 meta |
| customer-rankings   | `customer_id, name, sales_amount, order_count`                                                             |
| purchase-summary    | `customer_id, sales_amount, order_count, last_purchase_at`                                                 |
| product-preferences | `records: [{ product_id, product_title, order_count, quantity, sales_amount }]`                            |
| review-summary      | `review_count, average_rating, poor_review_count, rating_distribution`                                     |

低库存口径为 `0 < stock <= stock_lte`，缺货单独统计。商品销售额尚未分摊订单级优惠。看板展示实际退款与净成交额，利润及渠道分析未接入，不回退为旧演示数据。

## 写入和业务规则

- 商品创建提交 `title/description/price/stock`；编辑不提交库存，库存增减通过调整接口。
- 客户可空手机和邮箱提交 null。
- 订单创建只提交 `customer_id/items[{product_id,quantity}]`，不提交客户端金额和快照。状态选项按当前后端允许的转换提供；最终状态及库存变化由服务端校验。
- 库存调整提交 `product_id/quantity_delta/reason/note`；原因使用 `restock/stocktake/damage`。
- 评价提交 `rating/comment`，评分 1～5；每单评价数量和成交前置条件由服务端限制。
- 退款提交 `amount/reason/restock`。只登记业务记录，不调用支付渠道。普通订单累计全额退款时可选择整单回补，历史导入订单需单独盘点；剩余退款金额由服务端判断。
- 创建订单、库存调整、退款、导入均发送 Idempotency-Key。同一内容失败重试复用键，修改内容或成功后生成新键；重新选择文件视为新的上传意图。

## 数据任务

导入使用 multipart 的 `resource` 和 `file`，不是 resource_type。资源为 products / customers / orders。文件要求 UTF-8 CSV、最多 5 MiB 和 10000 行，每行 external_id 用于去重。

页面可下载仅包含表头的 CSV 模板：

| 资源      | 表头                                                     |
| --------- | -------------------------------------------------------- |
| products  | `external_id,title,description,price,stock`              |
| customers | `external_id,name,email,phone,address`                   |
| orders    | `external_id,customer_id,status,completed_at,items_json` |

商品 price 和历史订单明细 unit_price 均为整数分。历史订单 items_json 为商品快照数组，例如 `[{"product_id":1,"product_title":"下单时名称","quantity":2,"unit_price":1990}]`。导入历史订单不扣减当前库存。

导出使用 JSON `{ "resource": "orders", "filters": { "status": "completed" } }`。filters 值全部转为字符串，不传分页参数；服务端最多导出 10000 条。

任务字段使用 `id/kind/resource/status/total_rows/success_count/failure_count/message`。接口不返回原始上传文件名，页面以任务编号和资源类型识别。失败行使用 `line/message`。创建按 202 接收任务；queued / processing 时每 3 秒读取详情，完成、失败或离开页面停止。完成后下载文件，文件名优先使用 Content-Disposition。

## 覆盖与验证边界

经营概览、销售、商品库存、客户、订单、评价、数据任务和店铺设置均接入对应 HTTP 资源。聊天区使用同仓库后端的 POST SSE 接口，详见 [聊天契约](chat-sse.md)。2026-12-01 已在 localhost:5173 从前端实际 API 模块重新调用全部 46 个业务方法；真实模型因额度不足返回 402，未通过真实生成验收。

2026-11-29 使用真实后端和独立 PostgreSQL 完成验证：新增商品和客户、库存调整、创建与完成订单、评价、部分退款、看板统计、CSV 导入失败行及订单 CSV 下载均通过。八个业务页面的独立浏览器检查记录到 63 个 HTTP API 响应，未出现 HTTP 错误或页面运行异常。

前端构建、ESLint、后端 Go 测试及现有真实 PostgreSQL 集成测试通过。业务浏览器验证使用 bizpilot_integration 数据库；后端集成测试使用单独的 bizpilot_rest_test_live_20261129 数据库。本轮验证覆盖本地开发环境及退款记录管理，生产部署与支付渠道接入另行验证。

本机联调前端地址为 http://127.0.0.1:5180，代理至 http://127.0.0.1:18080。启动方式及证据见 [联调记录](integration-2026-11-29.md)。

当前推荐从仓库根目录执行 `start-local.ps1`，使用 localhost:5173 → 127.0.0.1:8080。之前的 5180 → 18080 是另一组本地进程，检查通过不能证明默认入口正在运行相同版本。修复与验证细节见 [2026-12-01 联调记录](integration-2026-12-01.md)。
