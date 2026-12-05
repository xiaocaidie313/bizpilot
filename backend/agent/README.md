# BizPilot Agent

基础 LLM 接入，独立 Go 模块 `bizpilot/agent`。HTTP client 使用标准库，命令行入口通过 `godotenv` 加载本地环境配置。

llm 包保留基础文本 Chat Completions client：`POST {LLM_BASE_URL}/chat/completions`。地址、模型和 API Key 均由调用方配置。经营 Agent 位于 inventory/，使用 Eino ADK ChatModelAgent + Runner 调用后端注入的店铺作用域工具；工具过程经 SSE 展示并持久化。查询之外仅能保存待审核建议或待确认记忆，不能采纳、采购、付款或修改库存。机会调查包含计划、经营取证与草稿门槛，详见 [机会经营闭环](../../docs/steps/13-opportunity-action-loop.md)。

## 运行示例

在本目录打开 PowerShell，准备 `.env` 配置后运行：

```powershell
# 首次配置时复制模板，再在 .env 中填写真实 Key；已有 .env 时直接运行。
Copy-Item .env.example .env
go run ./cmd/chat '你好，请介绍一下自己'
```

当前按硅基流动配置：`LLM_BASE_URL=https://api.siliconflow.cn/v1`，`LLM_MODEL=deepseek-ai/DeepSeek-V4.1-Flash`。client 自动追加 `/chat/completions`，最终请求地址为 `https://api.siliconflow.cn/v1/chat/completions`。

命令行入口自动加载当前工作目录中的 `.env`，已有进程环境变量优先；`llm.ConfigFromEnv` 本身只读取进程环境变量。真实密钥仅写入 `.env`，该文件及 `.env.*` 已加入 `.gitignore`，保留不含真实密钥的 `.env.example`。`LLM_BASE_URL`、`LLM_API_KEY`、`LLM_MODEL` 必填；`LLM_TIMEOUT` 默认 `60s`，必须为正数。

## 在代码中调用

```go
cfg, err := llm.ConfigFromEnv()
if err != nil {
    return err
}
client, err := llm.NewClient(cfg)
if err != nil {
    return err
}
response, err := client.Chat(ctx, llm.ChatRequest{
    Messages: []llm.Message{
        {Role: llm.RoleSystem, Content: "你是经营分析助手。"},
        {Role: llm.RoleUser, Content: "分析营业额下降时需要哪些数据？"},
    },
    MaxTokens: 1024,
})
if err != nil {
    return err
}
fmt.Println(response.Choices[0].Message.Content)
```

以上片段放在自己的函数中，导入 `bizpilot/agent/llm` 和 `fmt`，传入 `context.Context`。也可以直接通过 `llm.Config` 配置，`HTTPClient` 支持注入自定义 HTTP client。

client 可并发复用，不保存历史消息；多轮对话需要调用方追加 assistant 回复和新的 user 消息。返回值保留 choices、finish_reason 与 token 用量；`finish_reason=length` 时内容可能被截断。

请求默认不重试。非成功状态返回 `*llm.APIError`，可通过 `errors.As` 读取 HTTP 状态、服务端错误和请求 ID；超时、取消错误支持 `errors.Is`。成功响应最大读取 4 MiB。验证：`go test ./...`、`go vet ./...`。

协议参考：[DeepSeek Chat Completions 文档](https://api-docs.deepseek.com/api/create-chat-completion/)。真实调用需要自行配置有效 Key。

## 第一步库存 Agent

Eino v0.9.23，官方 OpenAI 兼容组件 v0.1.13；依赖固定在 go.mod/go.sum。库存工具由 backend service 注入，agent 模块不访问数据库。默认上限为8次模型请求、16次工具调用、180秒；工具串行执行，未注册工具被拒绝。模型使用同一份 agent/.env 配置，原有 llm 命令行入口继续可用。

用户已通过弹窗确定能力范围、框架、执行上限和记录方式。后续 Agent 设计仍需弹窗决定；参见 [第一步记录](../docs/steps/01-inventory-agent.md)。


### 经营调查执行预算

持久化聊天默认每次模型输出8192 token，提供方的推理token也计入输出。输出被截断时不执行半截工具参数，复用现有依据自动恢复一次，最高16384 token。显式请求`max_tokens`较小时保持该上限；不为恢复越过调用方指定额度。最后一次模型请求仍允许保存待审核草稿，真正保存后的回执可由系统生成，收尾文字失败不重复保存。

以下为可选服务端进程环境变量；不在前端输入密钥或运行参数：

| 环境变量 | 默认值 | 允许范围 |
| --- | --- | --- |
| BIZPILOT_AGENT_MODEL_REQUESTS | 8 | 2–16 |
| BIZPILOT_AGENT_TOOL_CALLS | 16 | 1–32 |
| BIZPILOT_AGENT_TIMEOUT | 180s | 10s–10m |
| BIZPILOT_AGENT_OUTPUT_TOKENS | 8192 | 256–16384 |
| BIZPILOT_AGENT_RECOVERY_OUTPUT_TOKENS | 16384 | 256–16384，不低于初始额度 |

`LLM_TIMEOUT`仍是单次提供方HTTP请求的超时（默认60s），与整个调查的180s不同。SSE每15s心跳避免前端将正常推理误判为断流。执行租约随总时限增加30s缓冲。上下文预算仍按98304字节估计，不是98304 token，也不是供应商模型的实际窗口声明。草稿、审批及采购权限不因增加预算而变化。
