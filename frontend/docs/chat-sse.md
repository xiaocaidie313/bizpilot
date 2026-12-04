# 经营助手 POST SSE 前端适配（当前持久化协议）

2026-12-03 更新：默认接口已迁移为 `shops/{shop_id}/conversations/{conversation_id}/chat`。下文“早期协议与验收”之前为当前协议；后面的完整 messages、页面内存及整段答案描述只适用于历史原型和后端兼容端点。

## 当前请求与历史

先 `POST /api/v1/shops/{shop_id}/conversations` 新建，再调用会话聊天接口：

```json
{"message":"这个商品哪些规格缺货？","client_request_id":"unique-request-id","context":{"shop_id":1,"module":"products","path":"/products","selected_product_id":2}}
```

前端只发本轮问题，后端从 PostgreSQL 加载历史并保持工具配对；`client_request_id` 可回退到 Idempotency-Key 请求头。重试用新的请求标识和 `retry_of_run_id`，不再附 message，仅允许最近一个失败/取消的问题。相同请求终态可回放且不再次调用模型；正在运行或同会话并发返回409。

`GET /conversations` 为分页列表，`GET /conversations/{id}/messages?limit=100&before_seq=...` 返回结构化消息、分页游标和相关 run/tool 审计。前端重建答案、工具依据及失败/取消状态，不把渲染文本当模型完整历史。浏览器只保存选中会话编号及配置；刷新可从服务端恢复内容。新建对话保留旧会话，删除按钮才删除服务端会话记录。

## 当前 SSE 与取消

```text
data: {"type":"run_started","run_id":12,"conversation_id":3,"status":"running","replayed":false}

data: {"type":"tool_start","call_id":"call-1","tool":"get_product","label":"商品详情与规格库存","arguments":{"product_id":2}}

data: {"type":"tool_result","call_id":"call-1","tool":"get_product","result":{"data":{}}}

data: {"type":"delta","text":"查询到当前库存"}

data: {"type":"run_finished","run_id":12,"status":"completed"}

data: [DONE]

```

文本来自模型 Stream，工具和文本均实时返回。status、tool_error 及 error 等帧由适配器处理，模型推理字段不展示。兼容解析器仍接受原有 event/delta/replace 等格式。连接超时默认20秒，无数据超时60秒；没有自动重连或 Last-Event-ID 续传。

`POST /runs/{run_id}/cancel {}` 取消，服务端同时保存已收到的部分文本及中断状态。刷新时进行中的 run 通过轮询识别终态；进程失联运行由租约维护恢复为失败，用户可以重新生成，不自动产生新的收费请求。取消不会撤销已保存的候选或草稿，但它们始终未确认、未执行。

支持页面对象、概览日期及筛选快照；对象归属由后端校验。历史摘要和长期记忆的具体边界、22项工具及本次隔离浏览器验收见 [Agent四阶段补齐](../../docs/steps/09-agent-foundation.md)。本次使用本地模拟流式模型，未请求真实付费模型。

## 早期协议与验收（历史记录，以下不是当前默认行为）

同仓库后端提供默认的 `POST /api/v1/shops/{shop_id}/chat/stream`，使用 Eino ADK 按需查询库存与商品，工具过程实时返回，最终答案整段返回；字段与生命周期见本文末尾“Eino 库存 Agent 第一小步”。真实 Eino 模型在明确授权后仅尝试1次，返回402额度不足，已停止；本地协议验收与真实模型结果分别记录。

## 配置

在「工作区设置 → 经营助手 · 流式对话」中配置：

| 配置         | 默认值                        | 说明                                                      |
| ------------ | ----------------------------- | --------------------------------------------------------- |
| 聊天接口地址 | `shops/{shop_id}/chat/stream` | 接口根地址下的相对路径；支持 `{shop_id}` 模板             |
| 连接超时     | 20 秒                         | 从请求开始到拿到有效响应头；HTTP 错误体读取也受该超时限制 |
| 无数据超时   | 60 秒                         | 相邻响应数据块的等待时间；心跳也会重置计时                |

超时可填 5～600 秒。相对地址基于业务接口根地址，例如默认 `/api/v1`、店铺 `1` 解析为 `/api/v1/shops/1/chat/stream`。以 `/` 开头的地址相对于当前站点，也可填写独立聊天服务的完整 HTTP / HTTPS 地址。`VITE_CHAT_STREAM_PATH` 提供首次加载的默认值，浏览器保存的设置优先；修改环境变量后需重启 Vite。

同源 `/api` 地址沿用现有 Vite 代理。独立服务需要允许前端来源及 POST / OPTIONS，允许 `Content-Type`、`Idempotency-Key` 请求头；如果需要从 HTTP 错误响应读取 `X-Request-ID`，还需将它加入 `Access-Control-Expose-Headers`。当前没有增加跨域 Cookie、登录或浏览器 API Key 功能。

## 默认请求

```http
POST /api/v1/shops/1/chat/stream
Accept: text/event-stream
Content-Type: application/json
Idempotency-Key: <本轮请求 UUID>
```

```json
{
  "stream": true,
  "messages": [
    { "role": "user", "content": "今天的销售如何？" },
    { "role": "assistant", "content": "上一轮已完成的回复。" },
    { "role": "user", "content": "帮我分析下一步。" }
  ],
  "context": {
    "shop_id": 1,
    "module": "sales",
    "path": "/sales"
  },
  "conversation_id": "服务端先前返回的会话 ID"
}
```

首次不传 `conversation_id`。历史包含用户问题和已完成的助手回复，停止或失败的部分回复不发送。上下文在点击发送时固定；切换业务页面不会改写进行中的请求。`conversation_id` 支持字符串或数字。服务端如保存历史，需自行协调客户端完整历史，避免重复追加。

每个新问题产生新的 `Idempotency-Key`；手动重新生成复用上次完整请求和键，不重复插入用户消息。前端不会自动重连或重放 POST，也不发送 `Last-Event-ID`。服务端如支持幂等，应对重复键提供可消费的 SSE 回复；如果不支持该头，手动重试可能再次执行服务端操作。

## 推荐响应

成功响应使用 `Content-Type: text/event-stream; charset=utf-8`，UTF-8 编码；每个事件以空行结束。代理需关闭会缓冲流式响应的配置，服务端应及时 flush。无新文本时可发送 `: ping\n\n` 心跳，间隔应小于无数据超时。

```text
event: meta
data: {"conversation_id":"chat-123"}

event: status
data: {"message":"正在读取经营数据…"}

event: delta
data: {"text":"今天的销售"}

event: delta
data: {"text":"表现如下。"}

event: done
data: {"conversation_id":"chat-123"}

```

| 事件                        | 数据                                                                 | 行为                             |
| --------------------------- | -------------------------------------------------------------------- | -------------------------------- |
| `delta` / `token` / `chunk` | `{"text":"增量"}`、`{"delta":"增量"}` 或 `{"content":"增量"}`        | 追加文本，重复文本也正常追加     |
| `snapshot` / `replace`      | `{"text":"完整回复"}`                                                | 替换当前助手回复                 |
| `meta`                      | `{"conversation_id":"chat-123"}`                                     | 保存当前会话标识                 |
| `status` / `progress`       | `{"message":"正在分析…"}`                                            | 显示生成状态，不写入答案历史     |
| `done` / `end` / `complete` | `{}`，可附完整 `text` / `content` / `answer`                         | 完成；附带文本时替换已显示内容   |
| `error`                     | `{"message":"失败原因","code":"MODEL_ERROR","request_id":"req-123"}` | 保留部分回复并显示错误与请求编号 |

也支持 `data: [DONE]`；没有 `event` 时读取 JSON 的 `type` 或 `event` 字段。兼容 OpenAI Chat Completions 风格的 `choices[0].delta.content`、`choices[0].message.content` 和 `finish_reason`。JSON `data` 对象可包裹业务字段；纯文本、JSON 字符串也可作为增量。未知元数据和工具事件不会作为回答显示，推理字段不展示。服务协议不同可修改 `src/features/chat/stream-protocol.ts`，请求体修改位于 `chat-controller.ts`。

必须明确发出完成事件或兼容的完成标记。直接关闭连接会显示「连接提前结束」，只有 `done` 而没有文本会显示空回复错误。以空行结束的事件才会提交；断流前未闭合的最后一个事件会丢弃。底层解析遵循 [WHATWG SSE 格式](https://html.spec.whatwg.org/multipage/server-sent-events.html#event-stream-interpretation)，处理 UTF-8 跨字节分片、CR / LF / CRLF、注释、空行及多行 `data`。

HTTP 非 2xx 支持读取 `{"error":{"message":"原因","code":"CODE","request_id":"req-123"}}` 或顶层同字段。200 但返回 HTML / JSON 等非 SSE 内容会显示协议错误，不会将页面源码展示为回复。

## 交互与生命周期

- Enter 发送，Shift + Enter 换行；中文输入法确认不触发发送。回复中可编辑下一条草稿，同一会话只允许一个请求。
- 「停止生成」取消网络读取并保留已收到的文本；失败或停止后的最后一条助手消息提供「重新生成」。新建对话会停止请求并清空当前会话及草稿。
- 收起侧栏、切换业务路由保持会话及流式请求；换店铺、业务接口根地址或聊天地址会停止原请求，切换到对应的独立会话。切回原配置能查看该会话已有内容。
- 会话和草稿只在本次页面内存中保存；刷新后清空。聊天地址与超时设置单独保存在浏览器。
- 回复追加时自动跟随底部；手动上滚查看历史时停止自动跟随，滚回底部恢复。助手回复按 Markdown 渲染，支持标题、强调、列表、引用、链接、代码块、GFM 表格及任务列表；SSE 更新时同步渲染。用户输入仍按纯文本显示。
- Markdown 使用 `react-markdown` 与 `remark-gfm`，跳过原始 HTML，并保留默认 URL 过滤；链接在新标签页打开。代码块及宽表格在各自容器内横向滚动，不撑宽对话区。
- 侧栏展开、收起、拖动分界线和窄屏布局沿用原有实现。

## 实现位置

- `src/lib/sse.ts`：增量事件分帧。
- `src/api/chat-stream.ts`：POST、读取、超时、中断、HTTP 错误。
- `src/features/chat/stream-protocol.ts`：服务事件到前端事件的适配。
- `src/features/chat/chat-controller.ts`：消息历史、批量文本更新、停止和重试。
- `src/features/chat/use-chat.ts`：路由上下文、店铺及接口隔离。
- `src/stores/chat-store.ts` / `chat-settings-store.ts`：内存会话与持久化配置。
- `src/features/chat/chat-settings.tsx`：工作区聊天配置。

真实模型回复、工具执行与服务器取消行为需在聊天接口实现后联调；浏览器取消请求并不保证服务端已停止模型或业务操作。

## 前端验证记录（2026-11-30）

- TypeScript / Vite 生产构建、ESLint 检查通过。
- 15 项临时定向检查通过：任意分片、UTF-8 中文及 emoji、SSE 行格式、事件转换、HTTP / 协议错误、提前结束、连接 / 无数据超时、心跳、外部取消、重复发送、部分回复、重试及清空会话。
- Playwright 连接独立临时 HTTP SSE 响应源，确认在服务端完成之前显示第一段文本；验证真实连接取消、错误展示、历史 / 会话标识、上下文快照、路由和侧栏切换、店铺及接口隔离、手动滚动及恢复跟随、鼠标 / 键盘调整宽度。
- 768、390、320px 视口下检查聊天头部和输入区无横向溢出。

上述 SSE 验证使用模拟流，业务接口在验证浏览器中被拦截，未验证真实模型服务，也未重新执行业务写入联调。

## Markdown 渲染验证（2026-12-02）

使用独立 HTTP SSE 响应源，在首段到达、尚未完成时确认标题、列表、引用、GFM 表格和未闭合代码块已经渲染；停止生成后保留已收到的代码。完整回复检查强调、行内代码、任务列表、删除线、链接、图片及原始 HTML / 危险链接过滤。图片加载时保持底部跟随，手动上滚时保持阅读位置。

1440、390、320px 宽度下，长代码和宽表格只在各自容器内横向滚动，对话区没有横向溢出。经营概览滚动到底后验证外层页面不再继续滚动，也检查了 400px 高窗口下弹窗的内容滚动。生产构建和 lint 通过。本次验证使用模拟业务数据及 SSE，没有调用真实模型或提交业务写入。

当前后端校验 context.shop_id 与路径一致；context 是页面元数据；现由四个只读工具按需查询本店库存、商品及销量。完整历史由前端提交，conversation_id 仅用于关联。后端当前不提供聊天幂等结果回放，重新生成会再次请求模型。

## Eino 库存 Agent 第一小步

默认店铺聊天接口现运行 Eino ADK，过程实时发事件、答案整段返回。请求体保持不变；meta 后发送 JSON type 为 status、tool_start、tool_result、tool_error 的 data 帧，最终 type=replace、text=完整答案，正常结束发 [DONE]。工具事件字段为 call_id、tool、label、arguments；成功增加 result（标准业务 envelope），失败增加 error.code/message。model_requests/tool_calls 为本轮计数。tool_error 表示查询失败，可继续由模型调整；event:error 表示整个运行失败，不发送 [DONE]。

页面以 call_id 更新依据卡片。查询结果展示真实整数分、库存、销量、分页及 meta 中的时间范围。停止/失败保留已完成卡片，重新生成替换本次卡片。对话与记录刷新后清空。库存接口错误处理、框架与边界见 [第一步设计](../../docs/steps/01-inventory-agent.md)。

运行开始后可先收到响应头和状态事件，因此余额不足等供应商错误通常通过 HTTP 200 内的 error SSE 报告；不能仅凭 HTTP 200 判断生成成功。
