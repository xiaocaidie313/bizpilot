package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"bizpilot/agent/llm"

	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	prompt := strings.TrimSpace(strings.Join(os.Args[1:], " "))
	if prompt == "" {
		return fmt.Errorf("usage: go run ./cmd/chat \"你好，请介绍一下自己\"")
	}
	if err := godotenv.Load(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cannot load .env: check file permissions and KEY=VALUE syntax")
	}
	cfg, err := llm.ConfigFromEnv()
	if err != nil {
		return err
	}
	client, err := llm.NewClient(cfg)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	response, err := client.Chat(ctx, llm.ChatRequest{Messages: []llm.Message{
		{Role: llm.RoleSystem, Content: "你是 BizPilot 经营助手，请用中文简洁回答。"},
		{Role: llm.RoleUser, Content: prompt},
	}})
	if err != nil {
		return err
	}
	fmt.Println(response.Choices[0].Message.Content)
	fmt.Fprintf(os.Stderr, "model=%s tokens=%d finish_reason=%s\n", response.Model, response.Usage.TotalTokens, response.Choices[0].FinishReason)
	return nil
}
