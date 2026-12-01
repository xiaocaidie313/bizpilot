# StorePilot PRD 实施进度

来源：用户提供的 StorePilot-Design.md（2026-12-01）。沿用当前 BizPilot 仓库 frontend/、backend/、backend/agent/，分小步交付。Agent框架以用户后续选定的Eino ADK为准。

| PRD 能力 | 当前状态 | 对应记录 |
| --- | --- | --- |
| React三栏、业务REST、店铺隔离、订单及库存一致性 | 已有基础实现与联调 | frontend/docs/integration-2026-12-01.md |
| 单Agent、只读库存工具、SSE依据与执行限制 | 第一步已实现，后续复验记录包含真实两轮对话通过 | docs/steps/01-inventory-agent.md；frontend/docs/integration-2026-12-01-recheck.md |
| 当前缺货/低库存信号、页面调查入口与上下文 | 第二步本地协议、数据及页面验收通过；本轮真实供应商调用0次 | docs/steps/02-inventory-signals.md |
| 服装店画像、经营目标、人工资金约束与只读工具 | 第三步独立PostgreSQL、两轮本地模拟及页面验收通过；真实供应商调用0次 | docs/steps/03-clothing-store-profile.md |
| SPU/SKU、服装规格属性、成本、采购及资金账本 | 待补业务底座；画像资金声明不等于实时账本 | PRD阶段一、P0依赖 |
| 指标字典、缺货天数/积压/增长检测 | 有基础销售库存统计，其余待数据与口径 | PRD阶段二 |
| 持续任务、行动草稿、授权、模拟执行和观测 | 待实现 | PRD阶段四 |
| 机会雷达、外部证据与验证任务 | 待实现 | PRD阶段五 |
| 结构化经营记忆、策略对照评估 | 待实现 | PRD阶段六 |

当前信号是按读取时库存计算的规则结果，不等于预测或持续经营任务。后续每步先明确可验收范围；Agent触发、工具、上下文、行动权限等新设计弹窗由用户决定。
