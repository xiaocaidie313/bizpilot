# 第五步：采购单、到货入库与采购成本记录

日期：2026-12-02。对应 PRD 阶段一采购底座、入库一致性及后续成本来源。

当前进度：前后端、采购 Agent 与依据展示已接通。用户已选择新增采购单查询/详情两个只读工具，允许引用本单进价、金额和到货记录，旧库存成本及销售毛利保持未知。当前共 7 个只读工具，真实模型供应商调用为 0 次，验收使用本地模拟。

## 本步范围

服装店按款式和颜色尺码创建采购单，记录供应商名称、采购数量、采购进价、计划到货日期及备注。供应商为本单文字记录，本步不做供应商档案管理。允许采购现有的未分规格商品，但不得给它虚构 SKU。

状态：`draft` 草稿 → `ordered` 已登记向供应商下单、待到货 → `received` 已整单入库。草稿或待到货可取消；已入库不能通过改状态取消。首版只支持整单到货，不做部分收货、改采购行或采购退货；录错可取消未入库单后重建。

这些是店主录入的业务记录，不自动向供应商下单、付款或修改店主声明的现金。`ordered` 不证明已经发货，预计到货是手工填写的计划，不是交付承诺。现货只在用户确认全部到货时增加。

## 成本与数据一致性

- 每张采购单保存不可变明细快照：款式名称、颜色、尺码、数量、单位采购成本和行金额；同一规格重复行在进价一致时合并，不同进价则拒绝。
- 金额统一人民币整数分，0 为显式零进价；创建时不允许缺少进价。采购单总金额最多 1000000000000 分。旧库存成本继续未知，不用本次进价反填全部旧库存。
- 采购成本是本单金额，不代表实际付款、库存估值、销售成本或销售毛利。本步没有选用 FIFO/移动平均等库存计价规则，也没有更改历史订单成本。
- 创建草稿及登记已下单都不增加现货。入库事务先锁采购单，再按商品编号顺序锁商品，维护每个 SKU、整款汇总、库存流水和采购状态；任一明细失败则全部回滚。
- 每个采购单最多一条 `purchase_receipts` 记录。相同幂等键重放首次结果；换键或不带键再次入库返回 409，不能重复增加库存；并发入库同样只成功一次。
- 流水 `source=purchase_receipt`，`source_id` 指向入库记录，入库记录关联采购单及其成本快照，保留完整追溯路径。已删除商品不可新入库，历史采购快照仍可读取。
- 业务数据按现有测试商家关联店铺隔离，模型与前端不能借本店采购单引用外店商品或规格。继续使用 handler → service → repo。

## REST 契约

统一前缀 `/api/v1/shops/{shop_id}`，标准 `{data,meta,pagination?}` 与错误结构，写入支持可选 `Idempotency-Key`。

| 方法与路径 | 行为 |
| --- | --- |
| GET /purchase-orders | 按 status/product_id/sku_id 分页查询摘要，支持 id/created_at/total_cost 排序，列表不含全部明细 |
| POST /purchase-orders | 保存采购草稿；传 supplier、items，以及可选 note/expected_at；返回 201 和可读取的 Location |
| GET /purchase-orders/{purchase_id} | 读取采购快照明细及可选入库记录 |
| PATCH /purchase-orders/{purchase_id} | 登记 ordered 或 canceled，不能直接设置 received |
| POST /purchase-orders/{purchase_id}/receipts | 提交空对象，确认整单到货；返回 201 和入库记录 Location |
| GET /purchase-orders/{purchase_id}/receipts/{receipt_id} | 按店铺及原采购单读取入库记录 |

每单 1～100 个输入行，每行 `product_id,sku_id?,quantity,unit_cost`。多规格款式必须传本款 SKU，未分规格商品不得传；单规格数量最大 100000000。供应商最多 200 字，备注最多 1000 字。`expected_at` 为带时区 RFC3339 或 null；列表参数重复、未知、越界或状态无效均拒绝。

只读响应注明 `cost_basis=purchase_order_snapshot`、`inventory_cost_basis=not_calculated`、`payment_status=not_recorded`。前端提供独立“采购入库”导航、草稿表单、状态筛选、成本及规格详情、整单到货确认；现有库存流水将新原因显示为“采购到货”。

## 验证记录

- 完整后端 Go 测试与 vet 通过，使用独立 PostgreSQL `bizpilot_rest_test_purchase_20261202`。包括既有商品/订单/SKU/画像回归、采购幂等与成本快照、跨店隔离、参数校验、并发只入库一次、任一明细失败时整单回滚。
- 前端 lint/build 通过；最终金额校验及流水文案修改后再次检查。构建仍有既有大包体积提示。
- Playwright 使用实际 `localhost:5173` 前端，通过 18085 临时业务后端和 `bizpilot_rest_test_purchase_browser_20261202` 测试；该临时后端没有模型客户端。
- 页面采购黑 M 2 件×80.01 元、黑 L 3 件×85.50 元，保存为 8001/8550 分单价及 41652 分总额；草稿和待到货现货均为 2 件。
- 手动确认全部到货后，现货变 7 件，黑 M=4、黑 L=3，入库成本 41652 分；已入库页面不再展示入库按钮，刷新仍保留相同记录。
- 另建草稿并取消，现货仍为 7；状态筛选正确，库存流水显示“采购到货”。正常路径 HTTP 失败 0、页面 JavaScript 错误 0，页面截图已查看。
- 刷新脚本最初误将聊天组件静态文件也拦截；收窄为只拦截聊天 POST 后重验通过，未修改应用加载逻辑。
- 主库迁移前后商品 11、订单 10、库存总量 114、明细 10 保留；验收采购单只写入独立库，主店铺采购单仍为 0。验收浏览器已恢复默认业务及聊天接口，临时服务验收后停止。

本工作区证据：`output/playwright/purchases-step5-{create,receive,cancel-filter,restore}.log` 与对应创建/入库 PNG。

## 采购 Agent 与验收补充

用户已在弹窗选择 `query_purchase_orders` / `get_purchase_order`，服务端沿用本店查询用例，模型不能选择店铺或写入采购。查询默认每页10单、最多20单；SKU筛选命中的是包含该SKU的整单，列表金额/件数仍为整单口径，明细显示该SKU进价和行金额。实际付款、旧库存成本和销售毛利未知，待到货不能计入当前现货。

后端新增采购Agent回归通过，独立库 `bizpilot_rest_test_purchase_agent_20261202`；覆盖分页/口径、先摘要再详情、入库后重新查数、跨店与写入参数拒绝、只读不产生入库记录。Eino模块测试/vet与前端lint/build通过。

实际前端通过18086和独立 `bizpilot_rest_test_purchase_agent_browser_20261202` 做3轮本地模拟：查询黑色L时能同时展示整单416.52元、SKU进价85.50元及行金额256.50元；人工在页面入库后，后续工具读取最新入库记录。第三轮携带5条历史消息与conversation_id，共6张工具依据卡。正常路径HTTP失败0、页面JS错误0，截图已查看，默认接口已恢复，临时模型服务验收后停止。

证据：`output/playwright/purchase-agent-step5-flow.log`、`purchase-agent-step5-evidence.png`、`purchase-agent-step5-received.png`。这些验证不代替真实模型质量评估。

用户最新授权为连续执行至机会雷达首版可用，期间不再弹窗；后续按 `docs/autonomous-through-radar.md` 推进，不使用真实模型余额。
