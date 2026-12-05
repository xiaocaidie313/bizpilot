# Agent 四阶段补齐与本地验收

日期：2026-12-03。依据用户提供的《经营助手-Agent四阶段开发方案》；产品仍为服装零售小店，继续使用现有 frontend、backend 和 backend/agent。原聊天原型依赖页面携带历史，本次补充服务端上下文、会话持久化、经营记忆与决策反馈。后端沿用 handler → service → repo，Runtime 仍为 Eino ADK ChatModelAgent + Runner，单 Agent、工具串行。

## 一、会话和运行

新增 conversations、conversation_messages、agent_runs、agent_tool_calls、conversation_summaries。结构化消息保存角色、内容、工具调用及 tool_call_id，不只保存展示文本；推理过程不对外暴露。服务端加载成功轮次和本轮问题，失败轮次不作为已完成事实注入。运行保存模型名、页面快照、部分文本、模型/工具次数、错误及供应商提供的 usage；未提供 usage 时为 null。

前端发送当前问题和 client_request_id，不发送整段历史。相同请求可回放终态，重复运行或同一会话并发请求返回409；重试仅针对最后一个失败或取消的提问，并复用该用户消息。切换会话和刷新后从服务端恢复，历史支持向前分页。删除会话会清除其消息、运行、工具及摘要，独立业务决策和已确认店铺记忆仍保留。

Eino 使用模型真实 Stream 接口，SSE 传文本 delta、工具过程、run_started/run_finished 等事件及 [DONE]。断线保存已收到的内容并停止执行；支持取消与重新生成，不承诺断点续接同一模型请求。每次运行保留4次模型请求、8次工具调用、60秒上限。90秒租约和15秒维护轮询将失联运行落为失败；数据库取消标记可通知其他服务实例。本地进程重启后可恢复历史及识别中断运行，不会悄悄重发收费请求。

## 二、页面与分析

页面上下文可包含本店商品/机会/任务编号、时间范围及筛选。概览使用实际已应用的日期；商品详情关闭后保留一个可见的当前商品标签，离开商品页清除。服务端检查对象归属与时间，页面快照不等于业务数据，用户明确指定的对象优先，现货和经营指标仍通过工具查新。

持久化 Agent 共22个工具：

| 类型 | 工具 |
| --- | --- |
| 库存、商品与店铺 | get_inventory_summary、query_products、get_product、get_product_sales_rankings、get_store_profile、get_product_metrics |
| 采购、任务与机会 | query_purchase_orders、get_purchase_order、query_business_tasks、get_business_task、query_opportunities、get_opportunity |
| 经营分析 | get_sales_trend、compare_periods、get_return_analysis、get_profit_analysis |
| 原文、偏好与决策 | get_conversation_history、get_store_memories、get_decision_history、get_decision |
| 待确认写入 | propose_store_memory、create_decision_draft |

前20个只读。两个写入工具仅保存候选/草稿，不能确认记忆、接受建议、下单或付款。工具调用开始前保存参数，完成后保存结果快照，失败和未注册调用也有审计。工具结果属于查询时快照。

销售趋势和等长区间比较复用订单口径。退款分析按窗口内成交订单截至查询时的有效退款计算，部分退款可计入退款订单率；缺少退货件数时件数退货率为 null。实际销售成本、毛利及毛利率缺成本时为 null，采购进价和假设售价不能冒充真实成本账本。

## 三、预算摘要与店铺记忆

Context Builder 使用保守的 UTF-8 序列化大小估计，不宣称精确 token 数。AGENT_CONTEXT_BUDGET 默认98304（96KB，2026-12-04 从64KB调整），允许16384～262144；预留系统提示、工具定义、输出和本轮工具结果空间。每次模型请求前再次整理历史和工具预览，仍超预算才拒绝发送。模型供应商实际 usage 与估计分开记录。

超过预算时只移出完整历史轮次，assistant 工具调用与结果成对保留。摘要方法 budgeted_extractive_v1 为无付费模型的确定性摘录：保留早期目标、近期内容、原文 message_id/seq、工具证据引用和截断/遗漏标记。全部原始消息仍在数据库，可按本会话消息编号或关键词读取；摘要不能替代最新经营查询。原文搜索限本店本会话，没有向量 RAG。

长期记忆支持 goal、preference、audience、supplier_constraint、risk_preference。Agent 仅在用户要求记住时提出 candidate；设置页可确认、拒绝、纠正、设到期时间和删除。只有已确认且未到期的当前版本参与新会话；同键新确认值替换旧值。纠正后不会继续注入旧来源摘录，人工修正记录为人工来源；删除清除内容及来源摘录。原始候选保留来源会话/消息与摘录供审核，不把实时库存存为偏好。现金约束仍以最新店铺画像为准。

## 四、机会调查到反馈

机会雷达“交给助手调查”准备当前机会问题，发送后 Agent 查询证据、反证、商品指标、店铺约束和历史反馈，可生成 pending 决策。草稿包括问题、建议、风险、目标、观察期和关联对象；生成时保存基线/证据快照。Agent 不填写进价、售价或本次预算，人工补齐后才可接受。

草稿修正产生版本和新快照；接受绑定当前版本和参数 hash，并按当前画像检查预算。接受后参数固定。状态为 pending → accepted/rejected，accepted → executed/canceled，executed → evaluated。接受建议不会更改库存或现金。

“登记已执行的行动”只记录店主已完成的事实。可引用本店对应商品/SKU、数量/成本匹配的已入库采购单，否则标记为未经验证的人工登记。采购入库仍走采购 API；决策接口不会重复入库或对外采购。实际超支事实如实保存并标记风险。

执行后可手动评估：未到期保存阶段观察，到期保存最终评估，比较同期成交及原始基线；缺少可靠基线时日均变化为空。全部反馈持久化，详情展示最近10次，历史反馈可按ID读取。最近3条案例会进入后续上下文，也能由 get_decision_history/get_decision 查回。反馈明确没有对照组，不能认定建议导致销量变化，实际毛利仍保持未知。原经营任务规则 Worker 的自动观测继续独立运行。

## REST 接口

下列路径均以 /api/v1/shops/{shop_id} 为前缀，完整字段与状态码见 backend/openapi.json。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET / POST | /conversations | 会话分页、新建 |
| GET / DELETE | /conversations/{conversation_id} | 读取、删除 |
| GET | /conversations/{conversation_id}/messages | before_seq、limit 分页及关联运行审计 |
| GET | /conversations/{conversation_id}/summary | 当前摘要与覆盖范围 |
| POST | /conversations/{conversation_id}/chat | 当前问题或 retry_of_run_id，SSE |
| GET | /runs/{run_id} | 运行、工具与错误记录 |
| POST | /runs/{run_id}/cancel | 请求停止 |
| GET / POST | /memories | 候选/确认记忆列表、新增 |
| GET / PATCH / DELETE | /memories/{memory_id} | 查看、版本化审核/修正、删除 |
| GET | /analytics/profit、/analytics/returns、/analytics/period-comparison | 经营分析 |
| GET / POST | /decisions | 筛选列表、新建待审核建议 |
| GET / PATCH | /decisions/{decision_id} | 详情、版本修正和状态流转 |
| POST | /decisions/{decision_id}/evaluate | 阶段或到期评估 |
| GET | /decisions/{decision_id}/feedback/{feedback_id} | 原始反馈 |
| GET | /decisions/{decision_id}/revisions/{revision_id} | 原始方案版本 |

聊天示例：

```json
{"message":"调查这个机会，结合库存和预算形成待审核建议","client_request_id":"owner-request-unique-id","context":{"shop_id":2,"module":"radar","path":"/radar","selected_opportunity_id":2}}
```

旧 /chat/stream 兼容接口仍依赖调用方完整历史，仅提供原有12个只读工具。前端默认地址已迁移为 shops/{shop_id}/conversations/{conversation_id}/chat；自定义聊天地址应同步更新。

## 本地验收与边界

- 隔离 PostgreSQL 全量后端回归通过（HTTP套件27.719秒），覆盖会话恢复、工具配对、幂等/并发/取消/租约恢复、摘要、候选记忆、决策版本/预算/反馈、店铺隔离及原业务接口。backend 与 agent 模块 go vet、Agent 单测通过；前端 lint 和生产构建通过。构建仍有既有的大包体积提示。
- Playwright 真实浏览器：两轮追问、刷新恢复工具与消息、会话切换；取消保存部分文本；503失败后重试无重复用户消息；候选不生效、确认/纠正/删除后跨会话读取正确。
- 长对话22轮全部完成，保存110条结构化原始消息，摘要版本19覆盖至seq100；刷新分页能回看22条用户问题。发现并修复工具结果预算不足，新增14轮工具回归覆盖。
- 商品选择和已应用日期正确进入运行快照。机会调查产生待审核草稿（3次模型请求、6次工具），未知成本/预算禁止接受，人工修正后批准V2。
- 决策闭环：隔离店库存344，采购入库后346，登记行动保持346，成交后345；阶段评估报告1件成交。仅在隔离库移动执行/成交时间验证到期分支，最终窗口含原演示订单共5件；新会话成功读取 target_reached 反馈。该结果不是实际经过观察期或真实模型经营效果。
- 全部新增验收使用本地模拟的 OpenAI 兼容流式服务，真实付费模型调用0次。这验证协议、业务数据、状态与界面链路；真实模型多轮调查的质量和成功率尚未重新验证。

浏览器日志和截图保留于本次工作区 output/playwright/agent-foundation-*。主店经营数据不参与验收写入。本次未新增登录接口、平台爬取、库存成本计价、实际付款、自动对外下单、无人值守模型计划、向量检索或因果实验；不能据此宣称整个原始 PRD 全部完成。

## 实际仓库交付

已按原文件哈希校验同步至 C:/Users/Liam/Desktop/BizPilot。同步时合并并保留现有概览指标图标、图表配色和聊天主题改动，合并后 lint/build 通过。根 start-local.ps1 已重新编译后端并完成增量建表，前端为 http://localhost:5173，后端为 http://127.0.0.1:8080/api/v1。

规范端口浏览器只读复核：默认前端代码使用持久化地址，会话、记忆、决策、利润、退款与区间比较接口均200，经营概览与经营决策页面无运行异常。主库仍为11个商品、10个订单、10条订单项、库存总数114；采购、经营任务、机会、演示店均0，新会话和决策均0。未向主店导入验收数据，也未发起模型请求。
