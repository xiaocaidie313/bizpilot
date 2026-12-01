# BizPilot Agent

基础 LLM 接入，独立 Go 模块 `bizpilot/agent`。HTTP client 使用标准库，命令行入口通过 `godotenv` 加载本地环境配置。

llm 包保留基础文本 Chat Completions client：`POST {LLM_BASE_URL}/chat/completions`。地址、模型和 API Key 均由调用方配置。库存 Agent 位于 inventory/，使用 Eino ADK ChatModelAgent + Runner 调用由后端注入的四个只读工具；工具过程经 SSE 实时展示，最终答案整段返回。它不使用 llm 包手写工具循环。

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

Eino v0.9.23，官方 OpenAI 兼容组件 v0.1.13；依赖固定在 go.mod/go.sum。库存工具由 backend service 注入，agent 模块不访问数据库。上限为4次模型请求、8次工具调用、60秒；工具串行执行，未注册工具被拒绝。模型使用同一份 agent/.env 配置，原有 llm 命令行入口继续可用。

用户已通过弹窗确定能力范围、框架、执行上限和记录方式。后续 Agent 设计仍需弹窗决定；参见 [第一步记录](../docs/steps/01-inventory-agent.md)。
