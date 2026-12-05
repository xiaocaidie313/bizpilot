# BizPilot 本地开发

同一仓库包含 `frontend/`、`backend/` 和 `backend/agent/`。浏览器通过后端访问 Agent 模型配置；当前 Agent 作为 Go 模块由后端引用，不需要启动第三个 HTTP 服务。

在本仓库根目录打开 PowerShell：

```powershell
./start-local.ps1
```

首次使用先在 frontend 中执行 `npm install`，并启动 Docker Desktop。模型配置放在 `backend/agent/.env`，字段参考 `backend/agent/.env.example`；真实密钥留在服务端。`./start-local.ps1 -SeedDemo` 仍生成早期咖啡联调样例。产品按 PRD 面向服装零售小店，新建店铺默认服饰，已支持款式/颜色/尺码库存；数据中心现可新建独立服装演示店，包含3款/12个SKU及28天固定经营场景，既有经营数据保留。

- 前端：http://localhost:5173
- 业务与聊天 API：http://127.0.0.1:8080/api/v1
- 前端默认聊天：`POST /api/v1/shops/{shop_id}/conversations/{conversation_id}/chat`
- 数据库：现有本地容器 `bizpilot-integration-20261129`，端口 55439，库 `bizpilot_integration`；重复启动保留数据。
- 日志及后端二进制：`.local-run/`。

直接在 `backend/` 执行 `go run ./cmd` 时会读取 `backend/.env`，它必须与上述本地数据库一致：`DB_DRIVER=postgres`、`DB_HOST=127.0.0.1`、`DB_PORT=55439`、`DB_USER=postgres`、`DB_NAME=bizpilot_integration`、`DB_SSLMODE=disable`；该本地容器使用 trust，`DB_PASSWORD` 为空。Docker Desktop 和原容器必须已启动。使用本地 `HTTP_ADDR=127.0.0.1:8080`，避免 IPv4/IPv6 两套后端分别占用端口。不要与 `start-local.ps1` 启动的后端同时运行。

若 `/health` 为200、`/shops/5` 为404而店铺列表只有默认测试店铺，先检查数据源；不要重建店铺或修改前端店铺编号来掩盖连接差异。启动脚本会检查前端配置的店铺能否从后端与前端代理读取。

脚本每次从当前仓库重新编译后端，再替换自己管理的后端进程，避免继续使用旧二进制。遇到其他进程占用 8080 时会报告 PID；先核对进程归属再处理。已有 Vite 服务会检查业务及聊天代理，代理错误时应重启该前端。若 127.0.0.1:5173 上另有项目，请使用上面的 localhost 地址。

默认聊天已改为服务端持久化会话：前端发送本轮问题、幂等请求标识与页面上下文，后端从 PostgreSQL 恢复完整消息和工具调用配对，使用 Eino ADK ChatModelAgent + Runner 执行并通过 SSE 流式返回文本及工具过程。刷新可恢复历史，支持切换、新建、分页、删除、取消和失败重试。每轮仍最多4次模型请求、8次工具调用、60秒。

持久化 Agent 提供23个工具：21个只读查询，以及只生成待审核建议、待确认记忆的2个工具；没有模型审批、采购执行或付款工具。上下文按预算整理为带原文编号的摘录摘要，保留全部原始消息；长期店铺偏好只有确认后才跨会话生效。机会调查可形成结构化决策草稿，经人工补充成本/预算和审核后登记已发生行动，再记录经营表现并供后续对话回查。详见 [四阶段补齐与验收](docs/steps/09-agent-foundation.md)。

旧 `POST /api/v1/shops/{shop_id}/chat/stream` 为兼容接口，仍由调用方携带历史，不能用于验证服务端会话保存。前端会迁移旧默认地址；自定义接口需要使用包含 `{conversation_id}` 的新地址。

2026-12-01 后续复验已通过真实模型两轮库存对话，覆盖库存概况、商品查询、商品销量排名和商品详情四个只读工具；连续追问的完整历史和会话标识正确，结果与业务 API 一致。此前402为早先验收的历史结果。复验时重新编译启动后端，加载当前 backend/agent/.env，并清理了确认属于 BizPilot 的重复后端实例。详见 [真实模型复验记录](frontend/docs/integration-2026-12-01-recheck.md)、[第一步记录](docs/steps/01-inventory-agent.md) 和 [既有业务联调](frontend/docs/integration-2026-12-01.md)。

第二步增加缺货/低库存信号与调查入口：经营概览及商品页展示当前信号，点击调查只准备草稿，手动发送后查询最新商品依据。此触发方式暂按用户方案1，待观察效果后复评。见 [第二步记录](docs/steps/02-inventory-signals.md) 和 [PRD进度](docs/prd-progress.md)。

第三步补充服装店画像与经营约束：设置页维护目标客群、服装品类、风格、经营目标和人工资金约束；`GET/PUT /api/v1/shops/{shop_id}/profile` 持久化并校验版本。`get_store_profile` 每次查询最新资料，依据卡区分零与未知。已通过独立 PostgreSQL 回归及两轮本地模拟页面验收，本轮真实模型调用0次。见 [第三步记录](docs/steps/03-clothing-store-profile.md)。

第四步接通服装款式/SPU、颜色尺码/SKU、规格库存及按规格下单/取消退款回补，商品 CSV 保留规格。商品详情及 `get_product` 同时返回已建档规格，Agent 区分部分规格缺货与整款缺货，未建档尺码保持未知。已通过独立 PostgreSQL、并发、页面与两轮本地模拟验收，未使用真实模型余额。见 [第四步记录](docs/steps/04-clothing-skus.md)。

第五步的采购入库前后端已接通：`/purchases` 页面按规格创建采购单、登记待到货、确认整单入库并保留本单采购成本。数据库事务与幂等防止重复加库存，旧库存成本和毛利保持未知；没有外部下单、付款或现金自动扣减。已通过独立 PostgreSQL、并发及页面验收，真实模型调用0次。采购Agent已新增两个只读工具，并通过3轮本地模拟验收，能区分整单与SKU金额、重新查询入库状态；旧库存成本/销售毛利未知。见 [第五步记录](docs/steps/05-purchase-receipts.md)。

第六步增加独立服装演示店、商品经营指标和14项口径字典；第七步补持久化经营任务、版本化计划、参数绑定审批、三情景模拟和带租约的后台规则观测；第八步接通机会雷达、手工趋势时序、来源与反证、店铺匹配及机会转验证任务。方案由店主输入，后台不自动调用付费模型；外部来源未自动接入，模拟不修改真实库存或现金。

可从 [机会雷达](http://localhost:5173/radar) 进入，在 [数据中心](http://localhost:5173/data) 新建服装演示店后点击“扫描经营机会”体验固定增长场景。外部趋势需在观察池记录同口径来源数据。设计、接口及实际验收见 [第六步](docs/steps/06-clothing-demo-and-metrics.md)、[第七步](docs/steps/07-business-tasks.md)、[第八步](docs/steps/08-opportunity-radar.md) 与 [PRD进度](docs/prd-progress.md)。此轮使用隔离数据库和本地模拟模型，真实付费模型调用0次；不代表PRD全部阶段已完成。

2026-12-03 补齐 SKU 成本与毛利：新采购入库创建 FIFO 成本批次，下单固定成本快照，取消和整单退货按原成本回补；旧现货、历史订单和无进价补库保持未知。商品页“成本与毛利”、订单成本明细、概览及销售分析均已接通。Agent 新增 get_inventory_cost，get_profit_analysis 可按商品/规格读取成本覆盖与毛利，决策新快照保存当时成本依据。部分未知成本或无法分配的商品退款不会被当作完整毛利；毛利不等于净利润。详见 [成本与毛利实现及验收](docs/steps/10-cost-and-profit.md)。
