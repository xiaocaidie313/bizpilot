# BizPilot 真实前后端联调记录

日期：2026-11-29（Asia/Shanghai）。工程目录：`C:\Users\Liam\Desktop\BizPilot`。

## 启动与访问

| 服务 | 地址或配置 |
| --- | --- |
| 前端 | `http://127.0.0.1:5180` |
| 后端 | `http://127.0.0.1:18080/api/v1` |
| 前端请求根地址 | `/api/v1`，由 Vite 转发到上述后端 |
| 数据库 | PostgreSQL，`127.0.0.1:55439 / bizpilot_integration` |
| 测试容器 | `bizpilot-integration-20261129` |
| 当前店铺 | `1`，BizPilot 测试店铺 |

本机可重复执行启动脚本：

```powershell
& 'C:\Users\Liam\Documents\ChatGPT\AI 经营助手\启动联调.ps1'
```

脚本使用已安装的 Docker、Go、Node 和前端依赖，准备独立测试数据库、初始化演示数据，并以隐藏后台进程启动服务。已有可用联调服务时直接复用。脚本已验证重复执行及前端重新启动。

服务日志保存在 `C:\Users\Liam\Documents\ChatGPT\AI 经营助手\.integration`。

## 连接问题与修复

默认端口 `8080` 上的旧后端只能返回健康检查，业务路径返回 404。本机 `5173` 的 IPv4 地址由其他项目占用，IPv6 localhost 上另有旧 BizPilot 前端。此次为 BizPilot 使用独立的 `5180 → 18080` 代理链路。

前端代码修复：

- 将业务辅助函数、工作区 Context 和 UI 样式变体移至独立模块，使组件模块满足 Fast Refresh 检查。
- 将 ECharts 的 `use` 导入别名为 `registerCharts`，避免被 React Hook 规则误判。
- 数据加载状态继续由请求标识计算，移除 effect 中重复的同步状态更新。
- 幂等键读取及重置通过稳定回调执行，保留失败重试复用键、成功后重置的行为。

本轮后端使用现有业务实现，实际写入均发生在独立联调数据库。

## 真实业务操作

通过 Playwright 操作实际页面，浏览器请求经过 Vite 代理进入真实 Go 后端。

| 流程 | 验证结果 |
| --- | --- |
| 新增商品 | 创建“联调咖啡1129”，页面 29.90 元保存为 2990 分，初始库存 10 |
| 库存调整 | 补货 5 件，页面及数据库库存更新为 15 |
| 新增客户 | 创建“联调客户1129”，空邮箱和手机号保存为 null |
| 创建订单 | 两件商品，后端金额为 5980 分，明细保留 2990 分成交单价，请求携带幂等键 |
| 订单库存 | 下单后库存从 15 扣减至 13 |
| 完成订单 | 状态更新为 completed，返回完成时间 |
| 订单评价 | 保存 5 分评价，订单详情与评价页面能够查询 |
| 部分退款 | 登记 980 分退款，记录回显成功 |
| 经营统计 | 成交额 28580 分、8 单、3 位成交客户、客单价 3573 分；退款 980 分、净成交额 27600 分 |
| CSV 导入 | 两行文件，一行成功、一行失败；页面显示第 3 行的“price 必须是非负整数” |
| CSV 导出 | 创建已完成订单导出任务，下载文件包含 8 笔订单及刚创建订单的商品快照 |

初始演示数据为 3 个商品、2 位客户、7 笔历史成交。联调过程中新增的数据保留在测试库，方便继续查看。

## 页面与自动检查

- 八个页面：经营概览、销售分析、商品与库存、客户洞察、订单管理、客户评价、数据中心、工作区设置。
- 全新浏览器会话检查记录到 63 个 HTTP API 响应，HTTP 错误为 0，页面运行异常为 0。
- `npm run lint`：通过。
- `npm run build`：通过，保留既有打包体积提示。
- `go test ./...`：通过；未配置独立 DSN 的集成测试会按设计跳过。
- 显式指定独立数据库后运行 `go test ./internal/http -run TestRESTIntegration -count=1 -v`：通过，覆盖现有测试中的库存事务、幂等、状态流转、门店范围、退款及数据任务等场景。

后端集成测试使用 `bizpilot_rest_test_live_20261129` 数据库，与浏览器联调用库分开。

## 本机验证产物

- 页面及请求检查日志：`C:\Users\Liam\Documents\ChatGPT\AI 经营助手\output\playwright\smoke-live.log`。
- 概览截图：`C:\Users\Liam\Documents\ChatGPT\AI 经营助手\output\playwright\overview-live.png`。
- 实际下载的订单 CSV：`C:\Users\Liam\Documents\ChatGPT\AI 经营助手\output\playwright\orders-live.csv`。

本轮覆盖本地开发环境及退款记录管理；登录、Agent 和支付渠道继续按后续阶段推进。
