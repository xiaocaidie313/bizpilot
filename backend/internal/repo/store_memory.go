package repo

import (
	"bizpilot/internal/types"
	"time"
)

func (r *Repository) CreateStoreMemory(v *types.StoreMemory) error {
	return normalize(r.db.Omit("Shop").Create(v).Error)
}
func (r *Repository) GetStoreMemory(shop, id uint) (types.StoreMemory, error) {
	var v types.StoreMemory
	err := r.db.Where("shop_id = ? AND id = ? AND status <> ?", shop, id, "deleted").First(&v).Error
	return v, normalize(err)
}
func (r *Repository) StoreMemories(shop uint, status, kind, key string, opt types.ListOptions) ([]types.StoreMemory, types.Pagination, error) {
	q := r.db.Model(&types.StoreMemory{}).Where("shop_id = ? AND status <> ?", shop, "deleted")
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if status == "confirmed" {
		q = q.Where("expires_at IS NULL OR expires_at > ?", time.Now())
	}
	if kind != "" {
		q = q.Where("type = ?", kind)
	}
	if key != "" {
		q = q.Where("key = ?", key)
	}
	return list[types.StoreMemory](q, opt, idSort)
}
func (r *Repository) ContextStoreMemories(shop uint) ([]types.StoreMemory, error) {
	v := []types.StoreMemory{}
	err := r.db.Where("shop_id = ? AND (status IN ?)", shop, []string{"confirmed", "deleted", "superseded"}).Order("updated_at desc").Limit(100).Find(&v).Error
	return v, normalize(err)
}
func (r *Repository) UpdateStoreMemory(v *types.StoreMemory, values map[string]any) error {
	return normalize(r.db.Model(v).Updates(values).Error)
}
func (r *Repository) SupersedeStoreMemories(shop uint, kind, key string, except uint) error {
	return normalize(r.db.Model(&types.StoreMemory{}).Where("shop_id = ? AND type = ? AND key = ? AND status = ? AND id <> ?", shop, kind, key, "confirmed", except).Updates(map[string]any{"status": "superseded"}).Error)
}
