package repo

import (
	"bizpilot/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *Repository) ConversationOwner() (uint, error) {
	var owner types.Owner
	err := r.db.Select("id").Where("username = ?", types.TestOwnerUsername).First(&owner).Error
	return owner.ID, normalize(err)
}

func (r *Repository) ownedConversations() *gorm.DB {
	owner := r.db.Model(&types.Owner{}).Select("id").Where("username = ?", types.TestOwnerUsername)
	return r.db.Model(&types.Conversation{}).Where("(owner_id IN (?) OR (owner_id = 0 AND scope_type = ?))", owner, "legacy")
}

func (r *Repository) FindScopedConversation(shop, owner uint, scope types.ConversationScope) (*types.Conversation, error) {
	rows := []types.Conversation{}
	err := r.db.Where("shop_id = ? AND owner_id = ? AND scope_type = ? AND scope_id = ?", shop, owner, scope.Type, scope.ID).Limit(1).Find(&rows).Error
	if err != nil {
		return nil, normalize(err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *Repository) EnsureScopedConversation(v *types.Conversation) error {
	if err := r.db.Omit("Shop").Clauses(clause.OnConflict{DoNothing: true}).Create(v).Error; err != nil {
		return normalize(err)
	}
	return normalize(r.db.Where("shop_id = ? AND owner_id = ? AND scope_type = ? AND scope_id = ?", v.ShopID, v.OwnerID, v.ScopeType, *v.ScopeID).First(v).Error)
}

func (r *Repository) ListScopedConversations(shop uint, kind string, id uint, opt types.ListOptions) ([]types.Conversation, types.Pagination, error) {
	q := r.ownedConversations().Where("shop_id = ?", shop)
	if kind == "global" {
		q = q.Where("scope_type IN ?", []string{"global", "legacy"})
	}
	if kind == "opportunity" {
		q = q.Where("scope_type = ? AND scope_id = ?", kind, id)
	}
	return list[types.Conversation](q, opt, map[string]string{"updated_at": "updated_at", "id": "id"})
}
