package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/trendapi"
	"bizpilot/internal/types"
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	_ "time/tzdata"
)

// Service 负责业务校验与用例编排，仓储是唯一持久化入口。
type Service struct {
	repo          *repo.Repository
	chat          types.ChatModel
	agentCancels  sync.Map
	trendClient   *trendapi.Client
	contextBudget int
}

func New(repository *repo.Repository, models ...types.ChatModel) *Service {
	s := &Service{repo: repository, trendClient: trendapi.New(), contextBudget: 98304}
	if value, err := strconv.Atoi(os.Getenv("AGENT_CONTEXT_BUDGET")); err == nil && value >= 16384 && value <= 262144 {
		s.contextBudget = value
	}
	if len(models) > 0 {
		s.chat = models[0]
	}
	return s
}
func response(data any, err error) (types.Response, error) {
	return types.Response{Data: data, Meta: metadata()}, err
}
func listed[T any](rows []T, page types.Pagination, err error) (types.Response, error) {
	return types.Response{Data: rows, Pagination: &page, Meta: metadata()}, err
}
func (s *Service) CheckShop(ctx context.Context, shop uint) error {
	found, err := s.repo.WithContext(ctx).HasShop(shop)
	if err != nil {
		return err
	}
	if !found {
		return missing()
	}
	return nil
}

// 幂等结果与业务写入共享同一事务；回放状态、Location 和响应体保持原样。
func (s *Service) mutate(ctx context.Context, m types.Mutation, fn func(*repo.Repository) (any, error)) (types.MutationResult, error) {
	result := types.MutationResult{Status: m.Status}
	if len(m.Key) > 128 {
		return result, bad("Idempotency-Key 最长 128 字节")
	}
	err := s.repo.WithContext(ctx).Transaction(func(tx *repo.Repository) error {
		record := types.IdempotencyRecord{Scope: m.Scope, Key: m.Key, RequestHash: m.RequestHash}
		if m.Key != "" {
			created, err := tx.ReserveIdempotency(&record)
			if err != nil {
				return err
			}
			if !created {
				saved, err := tx.LockIdempotency(m.Scope, m.Key)
				if err != nil {
					return err
				}
				if saved.RequestHash != m.RequestHash {
					return conflict("IDEMPOTENCY_CONFLICT", "同一幂等键不能用于不同请求")
				}
				result = types.MutationResult{Status: saved.Status, Payload: saved.Response, Location: saved.Location}
				return nil
			}
		}
		data, err := fn(tx)
		if err != nil {
			return err
		}
		result.Payload, err = json.Marshal(types.Response{Data: data, Meta: metadata()})
		if err != nil {
			return err
		}
		if m.Status == 201 || m.Status == 202 {
			encoded, _ := json.Marshal(data)
			var entity struct {
				ID uint `json:"id"`
			}
			_ = json.Unmarshal(encoded, &entity)
			result.Location = strings.TrimSuffix(m.Path, "/") + "/" + strconv.FormatUint(uint64(entity.ID), 10)
		}
		if m.Key != "" {
			return tx.SaveIdempotency(&record, map[string]any{"status": result.Status, "response": result.Payload, "location": result.Location})
		}
		return nil
	})
	return result, err
}
