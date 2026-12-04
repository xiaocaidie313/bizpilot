package model

import (
	"bizpilot/agent/inventory"
	"bizpilot/agent/llm"
	"bizpilot/internal/types"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/joho/godotenv"
	"io"
	"mime"
	"net/http"
	"os"
	"strings"
	"time"
)

// 模型客户端----复用 agent 配置和普通聊天 补充流式传输
type Client struct {
	inventoryModel          einomodel.BaseChatModel
	plain                   *llm.Client
	endpoint, apiKey, model string
	timeout                 time.Duration
	http                    *http.Client
}

func NewFromEnv(path string) (*Client, error) {
	if err := godotenv.Load(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("模型配置文件读取失败，请检查 AGENT_ENV_FILE 和 .env 格式")
	}
	cfg, err := llm.ConfigFromEnv()
	if err != nil {
		return nil, err
	}
	return New(cfg)
}
func New(cfg llm.Config) (*Client, error) {
	plain, err := llm.NewClient(cfg)
	if err != nil {
		return nil, err
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{}
	}
	agentModel, err := inventory.NewModel(context.Background(), cfg)
	if err != nil {
		return nil, err
	}
	return &Client{inventoryModel: agentModel, plain: plain, endpoint: strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/") + "/chat/completions", apiKey: strings.TrimSpace(cfg.APIKey), model: strings.TrimSpace(cfg.Model), timeout: cfg.Timeout, http: cfg.HTTPClient}, nil
}
func (c *Client) ModelName() string                       { return c.model }
func (c *Client) InventoryModel() einomodel.BaseChatModel { return c.inventoryModel }
func (c *Client) Chat(ctx context.Context, in llm.ChatRequest) (*llm.ChatResponse, error) {
	return c.plain.Chat(ctx, in)
}

// 开启流----先确认上游状态 再交给 handler 发送 SSE 响应头
func (c *Client) OpenStream(ctx context.Context, in types.ChatInput) (types.ChatStream, error) {
	payload := struct {
		llm.ChatRequest
		Model   string                   `json:"model"`
		Stream  bool                     `json:"stream"`
		Options *types.ChatStreamOptions `json:"stream_options,omitempty"`
	}{ChatRequest: in.LLMRequest(), Model: c.model, Stream: true, Options: in.StreamOptions}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	response, err := c.http.Do(req)
	if err != nil {
		cancel()
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_ = response.Body.Close()
		cancel()
		return nil, &types.ModelHTTPError{Status: response.StatusCode}
	}
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || mediaType != "text/event-stream" {
		_ = response.Body.Close()
		cancel()
		return nil, types.ErrModelProtocol
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	return &stream{ctx: ctx, cancel: cancel, body: response.Body, scanner: scanner, firstLine: true}, nil
}

type stream struct {
	ctx             context.Context
	cancel          context.CancelFunc
	body            io.ReadCloser
	scanner         *bufio.Scanner
	firstLine, done bool
}

func (s *stream) Close() error { s.cancel(); return s.body.Close() }

// 逐事件解析----保留 reasoning_content、finish_reason 和 usage 等原始字段
func (s *stream) Next() (json.RawMessage, error) {
	if s.done {
		return nil, io.EOF
	}
	for {
		var lines []string
		size := 0
		event := ""
		hasData := false
		for s.scanner.Scan() {
			line := s.scanner.Text()
			if s.firstLine {
				line = strings.TrimPrefix(line, "\ufeff")
				s.firstLine = false
			}
			if line == "" {
				if hasData || event != "" {
					break
				}
				continue
			}
			if strings.HasPrefix(line, ":") {
				continue
			}
			field, value, found := strings.Cut(line, ":")
			if !found {
				value = ""
			}
			value = strings.TrimPrefix(value, " ")
			if field == "event" {
				event = value
			}
			if field == "data" {
				hasData = true
				size += len(value) + 1
				if size > 1<<20 {
					return nil, types.ErrModelProtocol
				}
				lines = append(lines, value)
			}
		}
		if err := s.scanner.Err(); err != nil {
			if s.ctx.Err() != nil {
				return nil, s.ctx.Err()
			}
			return nil, err
		}
		if !hasData {
			if event == "error" {
				return nil, types.ErrModelProtocol
			}
			if event != "" {
				continue
			}
			if s.ctx.Err() != nil {
				return nil, s.ctx.Err()
			}
			return nil, io.ErrUnexpectedEOF
		}
		raw := strings.Join(lines, "\n")
		if strings.TrimSpace(raw) == "[DONE]" {
			if event == "error" {
				return nil, types.ErrModelProtocol
			}
			s.done = true
			return nil, io.EOF
		}
		var chunk map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &chunk) != nil || chunk == nil {
			return nil, types.ErrModelProtocol
		}
		if value, ok := chunk["error"]; event == "error" || (ok && string(value) != "null") {
			return nil, types.ErrModelProtocol
		}
		if _, choices := chunk["choices"]; !choices {
			if _, usage := chunk["usage"]; !usage {
				return nil, types.ErrModelProtocol
			}
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, []byte(raw)); err != nil {
			return nil, types.ErrModelProtocol
		}
		return json.RawMessage(compact.Bytes()), nil
	}
}
