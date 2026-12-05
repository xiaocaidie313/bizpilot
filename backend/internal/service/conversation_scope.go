package service

import (
	"bizpilot/internal/repo"
	"bizpilot/internal/types"
	"context"
	"fmt"
)

func conversationScopeTitle(tx *repo.Repository, shop uint, scope types.ConversationScope) (string, error) {
	switch scope.Type {
	case "global":
		if scope.ID != 0 {
			return "", bad("全局会话scope_id必须为0")
		}
		return "店铺经营对话", nil
	case "opportunity":
		if scope.ID == 0 {
			return "", bad("机会会话需要有效scope_id")
		}
		o, err := tx.GetOpportunity(shop, scope.ID, false)
		if err != nil {
			return "", err
		}
		return clipped(fmt.Sprintf("机会 #%d · %s", o.ID, o.Title), 100), nil
	default:
		return "", bad("会话范围支持global或opportunity")
	}
}

func (s *Service) ResolveConversation(ctx context.Context, shop uint, scope types.ConversationScope) (types.Response, error) {
	var result *types.Conversation
	err := s.repo.WithContext(ctx).ReadSnapshot(func(tx *repo.Repository) error {
		if _, err := conversationScopeTitle(tx, shop, scope); err != nil {
			return err
		}
		owner, err := tx.ConversationOwner()
		if err != nil {
			return err
		}
		result, err = tx.FindScopedConversation(shop, owner, scope)
		return err
	})
	return types.Response{Data: result, Meta: types.Map{"scope": scope, "created": false}}, err
}

func createScopedConversation(tx *repo.Repository, shop uint, in types.ConversationInput) (types.Conversation, error) {
	id := uint(0)
	if in.ScopeID != nil {
		id = *in.ScopeID
	}
	scope := types.ConversationScope{Type: in.ScopeType, ID: id}
	title, err := conversationScopeTitle(tx, shop, scope)
	if err != nil {
		return types.Conversation{}, err
	}
	owner, err := tx.ConversationOwner()
	if err != nil {
		return types.Conversation{}, err
	}
	value := types.Conversation{ShopID: shop, OwnerID: owner, ScopeType: scope.Type, ScopeID: &id, Title: title}
	err = tx.EnsureScopedConversation(&value)
	return value, err
}

func contextOpportunity(in types.ChatContext) uint {
	if in.SelectedOpportunityID != nil {
		return *in.SelectedOpportunityID
	}
	if in.RelatedOpportunityID != nil {
		return *in.RelatedOpportunityID
	}
	return 0
}
