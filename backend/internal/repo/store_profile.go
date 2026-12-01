package repo

import (
	"bizpilot/internal/types"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *Repository) GetStoreProfile(shop uint) (types.StoreProfile, error) {
	profile := types.StoreProfile{ShopID: shop}
	err := r.db.Where("shop_id = ?", shop).First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return profile, nil
	}
	return profile, normalize(err)
}

// Lock the parent even on the first save, when there is no profile row to lock.
func (r *Repository) LockProfileShop(shop uint) error {
	var parent types.Shop
	return normalize(r.db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&parent, shop).Error)
}

func (r *Repository) SaveStoreProfile(profile *types.StoreProfile) error {
	return normalize(r.db.Omit("Shop").Save(profile).Error)
}
