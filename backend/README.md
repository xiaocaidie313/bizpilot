# BizPilot 后端

后端采用 `handler → service → repo` 三层结构，HTTP 路由及 OpenAPI 契约保持原有定义。

## 目录与职责

```text
cmd/
  main.go                 # 创建依赖、启动 HTTP 服务和后台任务
  seed/main.go            # 初始化测试店铺及演示数据
internal/
  http/router.go          # 组装 repo、service、handler，创建 Gin Engine
  handler/
    routes.go             # 注册 RESTful 路由
    handler.go            # JSON 绑定、请求 ID、错误响应、门店中间件
    catalog.go            # 店铺、商品、客户 HTTP 处理
    orders.go             # 订单、库存、退款 HTTP 处理
    reviews.go            # 评价 HTTP 处理
    analytics.go          # 统计 HTTP 处理
    tasks.go              # 数据任务 HTTP 处理
    files.go              # multipart 上传与文件下载
  service/
    service.go            # 用例入口、事务编排及幂等回放
    catalog.go            # 商品与客户规则
    orders.go             # 下单、库存检查、状态流转及退款规则
    reviews.go            # 评价规则
    analytics.go          # 成交统计、客户分析与排名
    filters.go            # 共用筛选条件及排序、分页校验
    tasks.go              # 后台任务、CSV 导入与去重
    exports.go            # 导出规则及 CSV 生成
    demo.go               # 可重复执行的演示数据初始化
    helpers.go            # 金额、时间、CSV 等共用规则
  repo/
    repo.go               # GORM 封装、事务、只读快照、错误归一化
    catalog.go            # 店铺、商品、客户数据库访问
    orders.go             # 订单、库存行锁、退款及成交集合查询
    reviews.go            # 评价数据库访问
    tasks.go              # 数据任务、幂等记录及导入凭证数据库访问
  types/
    modal.go              # 持久化模型
    api.go                # 输入 DTO、筛选条件、结果及业务错误
    type.go               # 购买记录与偏好结构
  db/                     # 数据库连接、迁移和基础测试身份初始化
  config/                 # 环境配置
openapi.json              # HTTP 契约
```

## 调用关系

1. handler 解析路径、查询、JSON 或文件，将普通 DTO 传给 service，并输出 HTTP 响应。
2. service 校验业务规则，通过 repo 查询或持久化数据，协调事务中的多个业务动作。
3. repo 执行 GORM 查询、更新、软删除和行锁，将数据库错误转换为统一业务错误。

service 的公开方法接收 `context.Context`；handler 传入当前请求的 context，后台任务使用应用生命周期 context。service 不依赖 Gin、GORM 或 HTTP 请求对象，后续 Agent 可以直接调用业务用例。

`internal/http` 保留 `SetupRouter` 和 `SetupRouterWithContext` 装配入口；`cmd/main.go` 使用同一个 service 实例启动 HTTP 处理和后台任务。

## 事务与行为约定

- service 通过 `repo.Transaction` 获得绑定同一个事务的仓储。订单、明细、库存及流水一起提交或回滚。
- 商品锁、订单锁和幂等记录锁在 repo 实现，锁定顺序和原有行为一致。
- 幂等结果和业务变更保存在同一事务；重试沿用已保存的状态码、响应体和 `Location`。
- 导入每行使用独立事务，并通过店铺、资源和 `external_id` 去重。
- 导出与列表复用普通筛选 DTO，通过 repo 的可重复读只读快照生成 CSV。
- 现有路由、JSON 字段、金额单位、分页、统计口径及固定测试身份沿用原有契约。
- 本次调整业务代码位置和依赖关系，持久化模型及迁移清单保持原有定义。

## 运行与检查

配置参考 `.env.example`。在 backend 目录运行：

```powershell
go run ./cmd
```

初始化演示数据：

```powershell
go run ./cmd/seed
```

运行普通检查：

```powershell
go test ./...
go vet ./...
```

现有真实 PostgreSQL 集成测试通过 `BIZPILOT_TEST_DSN` 显式启用，数据库名称必须以 `bizpilot_rest_test_` 开头。未设置 DSN 时跳过该项测试。集成场景覆盖订单事务、并发库存、幂等重试、状态流转、门店范围、退款、统计边界及导入导出。

`internal/http/architecture_test.go` 同时约束三层依赖，防止数据库访问回流到 handler，或 Web 框架进入 service、repo。

## 前端聊天接口与本地启动

在仓库根目录执行 `./start-local.ps1`，统一使用 localhost:5173 → 127.0.0.1:8080。脚本从当前源码编译，复用现有本地数据库，并从同仓库的 `backend/agent/.env` 加载模型配置。日志位于根目录 `.local-run`。

前端默认调用 `POST /api/v1/shops/{shop_id}/chat/stream`。handler 校验店铺归属并解析 ShopChatInput；service 验证 context 与路径一致并处理会话关联标识；模型客户端复用 `agent/llm`。原有 `POST /api/v1/chat/completions` 保留。

请求包含 `stream:true/messages/context{shop_id,module,path}/conversation_id?`。返回先发 `event: meta` 与 conversation_id，再转发 Chat Completions 增量，最后发 `[DONE]`；上游错误、心跳和断开取消沿用既有行为。历史由前端完整提交，服务端不重复追加或持久化。当前聊天不提供 Idempotency-Key 结果回放，手动重试会再次调用模型。

真实模型当前返回 `MODEL_INSUFFICIENT_BALANCE`（HTTP 402）；恢复可用额度后仍需从页面验收真实流式回复。回归记录：[2026-12-01 本地联调](../frontend/docs/integration-2026-12-01.md)。

库存聊天入口现使用同仓库 agent/inventory 的 Eino ADK。四个只读工具复用业务 service；工具参数严格校验且不能指定其他 shop_id。运行开始后立刻返回 SSE 响应头，运行中模型错误通过 error 事件返回，HTTP 状态保持200。完整普通聊天接口仍沿用既有行为。设计和执行上限见 [第一步记录](../docs/steps/01-inventory-agent.md)。
