# BizPilot 本地开发

同一仓库包含 `frontend/`、`backend/` 和 `backend/agent/`。浏览器通过后端访问 Agent 模型配置；当前 Agent 作为 Go 模块由后端引用，不需要启动第三个 HTTP 服务。

在本仓库根目录打开 PowerShell：

```powershell
./start-local.ps1
```

首次使用先在 frontend 中执行 `npm install`，并启动 Docker Desktop。模型配置放在 `backend/agent/.env`，字段参考 `backend/agent/.env.example`；真实密钥留在服务端。`./start-local.ps1 -SeedDemo` 仍生成早期咖啡联调样例。产品按 PRD 面向服装零售小店，新建店铺默认服饰；服装规格与演示数据随后续 SPU/SKU 底座补齐，本步保留原经营数据。

- 前端：http://localhost:5173
- 业务与聊天 API：http://127.0.0.1:8080/api/v1
- 前端默认聊天：`POST /api/v1/shops/{shop_id}/chat/stream`
- 数据库：现有本地容器 `bizpilot-integration-20261129`，端口 55439，库 `bizpilot_integration`；重复启动保留数据。
- 日志及后端二进制：`.local-run/`。

脚本每次从当前仓库重新编译后端，再替换自己管理的后端进程，避免继续使用旧二进制。遇到其他进程占用 8080 时会报告 PID；先核对进程归属再处理。已有 Vite 服务会检查业务及聊天代理，代理错误时应重启该前端。若 127.0.0.1:5173 上另有项目，请使用上面的 localhost 地址。

聊天接口接收前端的完整 messages、context 和可选 conversation_id，返回 SSE。历史由前端携带，会话标识只用于关联，不代表服务端保存历史；页面上下文也不代表已读取经营数据。当前库存助手使用 Eino ADK ChatModelAgent + Runner，支持库存概况、商品查询、商品详情、销量排名及店铺画像五个只读业务工具；最多4次模型请求、8次工具调用、60秒。工具依据实时展示，最终答案整段返回，记录保存在页面内存。详见 [第一步设计与验收](docs/steps/01-inventory-agent.md)。

2026-12-01 后续复验已通过真实模型两轮库存对话，覆盖库存概况、商品查询、商品销量排名和商品详情四个只读工具；连续追问的完整历史和会话标识正确，结果与业务 API 一致。此前402为早先验收的历史结果。复验时重新编译启动后端，加载当前 backend/agent/.env，并清理了确认属于 BizPilot 的重复后端实例。详见 [真实模型复验记录](frontend/docs/integration-2026-12-01-recheck.md)、[第一步记录](docs/steps/01-inventory-agent.md) 和 [既有业务联调](frontend/docs/integration-2026-12-01.md)。

第二步增加缺货/低库存信号与调查入口：经营概览及商品页展示当前信号，点击调查只准备草稿，手动发送后查询最新商品依据。此触发方式暂按用户方案1，待观察效果后复评。见 [第二步记录](docs/steps/02-inventory-signals.md) 和 [PRD进度](docs/prd-progress.md)。

第三步补充服装店画像与经营约束：设置页维护目标客群、服装品类、风格、经营目标和人工资金约束；`GET/PUT /api/v1/shops/{shop_id}/profile` 持久化并校验版本。`get_store_profile` 每次查询最新资料，依据卡区分零与未知。已通过独立 PostgreSQL 回归及两轮本地模拟页面验收，本轮真实模型调用0次。见 [第三步记录](docs/steps/03-clothing-store-profile.md)。
