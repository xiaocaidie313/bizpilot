# 第一步：库存查询与缺货解释

来源：2026-12-01 用户提供的 StorePilot-Design.md 及本次弹窗选择。总体方案是规划，本轮只实现一个小闭环。

> 后续真实复验记录已包含两轮成功库存对话，Agent目录现为backend/agent/。见 [复验记录](../../frontend/docs/integration-2026-12-01-recheck.md)。下文原验收结果按发生时间保留。

## 用户已决定

| 设计项 | 本轮选择 |
| --- | --- |
| 业务链路 | 库存查询与缺货解释 |
| 决策方式 | 模型自主选择只读工具，服务端校验执行 |
| 框架 | CloudWeGo Eino ADK，ChatModelAgent + Runner |
| 组织 | agent/ 模块内单 Agent，工具串行执行；后端注入业务查询 |
| 工具 | 库存概况、商品查询、商品详情、商品销量排名 |
| 上限 | 最多4次模型请求、8次工具执行、60秒 |
| 前端 | 工具过程实时展示，最终答案完整返回 |
| 保存 | 页面内存，刷新清空；会话ID是关联标识 |

用户后续指定 Eino，替换了之前的自研 Runtime 选择。其余已确认选项继续生效。今后涉及 Agent 的新设计选择，继续弹窗由用户决定。

## 本轮实现

- agent/inventory：使用 Eino ADK 执行模型—工具循环。模型组件使用官方 OpenAI 兼容组件，沿用 agent/.env 配置；Eino 版本与依赖固定在 go.mod/go.sum。
- backend/internal/service/inventory_agent.go：注入四个只读查询，复用现有 service，店铺绑定已验证的路由参数。工具参数不接受 shop_id、SQL 或写入动作。
- 前端聊天区：接收 tool_start、tool_result、tool_error，展示查询状态、条件、商品库存/价格、销量、分页与时间范围。失败、取消或超限时保留已取得依据。
- 沿用 POST /api/v1/shops/{shop_id}/chat/stream。meta → status/工具事件 → replace → [DONE]；异常发送 error，不发送正常完成标记。

工具销量时间默认与现有业务服务一致：最近7天（含今天，截至查询时刻），实际范围以 meta 为准。缺货与低库存分别统计；销量排名未上榜不等于零销量。当前数据没有采购周期，不能据此预测断货日期或编造采购数量。

## 验收

1. 在本地库存页打开经营助手，询问“当前店铺哪些商品库存不足？结合销量解释”。
2. 查看模型选择的查询过程，展开库存和销量依据，核对页面业务数据。
3. 核对最终答案与已取得的依据；遇数据不足需明确说明。
4. 停止生成后保留已完成的依据；超限后停止且显示原因。
5. 刷新后清空本轮对话和工具记录。

真实模型与协议验收分开记录。协议验收可使用临时模型服务，但必须标记模拟；不得把模拟模型的回答当作真实供应商推理验收。

参考：[Eino ADK ChatModelAgent](https://www.cloudwego.io/docs/eino/core_modules/eino_adk/agent_implementation/chat_model/)。

## 本轮验收结果

- agent/backend 的 Go 测试与 go vet 通过；独立 PostgreSQL 库 bizpilot_rest_test_inventory_20261201 验证真实业务查询、结果回灌与店铺隔离。
- 前端 lint 与生产构建通过。
- localhost:5173 页面通过临时模拟模型 + 真实 Eino ADK + 真实业务库验证四工具、完整答案、库存57件/缺货1个/低库存2个、停止后保留依据、4次模型上限及刷新清空。模拟回答在页面明确标记。
- 临时模型验收服务已停止，验收浏览器已恢复默认聊天接口。
- 真实 Eino 模型联调最初因缺少数据发送授权被自动审批拒绝。用户随后明确允许发送本轮只读经营数据，并要求只试一两次。临时验收在 HTTP 层设置最多2次供应商请求、每次最多256输出 token、关闭思考；首个请求即返回 MODEL_INSUFFICIENT_BALANCE（供应商 HTTP 402）。实际只发送1次，没有继续第二次；没有工具结果或正常完成标记。真实模型生成未通过。

证据位于工作区 output/playwright/inventory-step1-normal.log、inventory-step1-flows.log、inventory-step1-evidence.png。

本次授权仅针对上述1—2次只读联调，不代表允许后续自动反复调用。后续模型或 Agent 设计变更仍按用户要求弹窗决定。真实调用证据：output/playwright/inventory-step1-live-model.sse.txt。
