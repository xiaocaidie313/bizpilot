package repo

import (
	"bizpilot/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

func (r *Repository) shopQuery() *gorm.DB {
	return r.db.Model(&types.Shop{}).Where("id IN (SELECT shop_id FROM owner_shops WHERE owner_id IN (SELECT id FROM owners WHERE username = ?))", types.TestOwnerUsername)
}
func (r *Repository) HasShop(shop uint) (bool, error) {
	var count int64
	err := r.shopQuery().Where("shops.id = ?", shop).Count(&count).Error
	return count > 0, normalize(err)
}
func (r *Repository) FirstShop() (types.Shop, error) {
	var s types.Shop
	err := r.shopQuery().Order("id").First(&s).Error
	return s, normalize(err)
}
func (r *Repository) ListShops(opt types.ListOptions) ([]types.Shop, types.Pagination, error) {
	return list[types.Shop](r.shopQuery(), opt, map[string]string{"id": "id", "name": "name", "created_at": "created_at"})
}
func (r *Repository) GetShop(id uint) (types.Shop, error) {
	var s types.Shop
	err := r.db.First(&s, id).Error
	return s, normalize(err)
}
func (r *Repository) CreateShop(s *types.Shop) error {
	var owner types.Owner
	if err := r.db.Where("username = ?", types.TestOwnerUsername).First(&owner).Error; err != nil {
		return normalize(err)
	}
	if err := r.db.Create(s).Error; err != nil {
		return normalize(err)
	}
	return normalize(r.db.Model(&owner).Association("Shops").Append(s))
}
func (r *Repository) UpdateShop(id uint, updates map[string]any) (types.Shop, error) {
	if err := r.db.Model(&types.Shop{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return types.Shop{}, normalize(err)
	}
	return r.GetShop(id)
}

func (r *Repository) productQuery(shop uint, f types.ProductFilter) *gorm.DB {
	q := r.db.Model(&types.Product{}).Where("shop_id = ?", shop)
	if f.Keyword != "" {
		q = q.Where("LOWER(title) LIKE ?", "%"+strings.ToLower(f.Keyword)+"%")
	}
	if f.MinPrice != nil {
		q = q.Where("price >= ?", *f.MinPrice)
	}
	if f.MaxPrice != nil {
		q = q.Where("price <= ?", *f.MaxPrice)
	}
	if f.StockLTE != nil {
		q = q.Where("stock <= ?", *f.StockLTE)
	}
	return q
}
func (r *Repository) ListProducts(shop uint, f types.ProductFilter, opt types.ListOptions) ([]types.Product, types.Pagination, error) {
	return list[types.Product](r.productQuery(shop, f), opt, map[string]string{"id": "id", "title": "title", "price": "price", "stock": "stock", "created_at": "created_at"})
}
func (r *Repository) ProductsAll(shop uint) ([]types.Product, error) {
	rows := []types.Product{}
	err := r.productQuery(shop, types.ProductFilter{}).Find(&rows).Error
	return rows, normalize(err)
}
func (r *Repository) GetProduct(shop, id uint, lock, deleted bool) (types.Product, error) {
	q := r.db
	if deleted {
		q = q.Unscoped()
	}
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var p types.Product
	err := q.Where("shop_id = ?", shop).First(&p, id).Error
	return p, normalize(err)
}
func (r *Repository) LockProducts(shop uint, ids []uint) ([]types.Product, error) {
	var rows []types.Product
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("shop_id = ? AND id IN ?", shop, ids).Order("id").Find(&rows).Error
	return rows, normalize(err)
}
func (r *Repository) CreateProduct(p *types.Product) error { return normalize(r.db.Create(p).Error) }
func (r *Repository) UpdateProduct(p *types.Product, updates map[string]any) error {
	return normalize(r.db.Model(p).Updates(updates).Error)
}
func (r *Repository) SetStock(shop, id uint, stock int, deleted bool) error {
	q := r.db.Model(&types.Product{})
	if deleted {
		q = q.Unscoped()
	}
	return normalize(q.Where("id = ? AND shop_id = ?", id, shop).Update("stock", stock).Error)
}
func (r *Repository) DeleteProduct(shop, id uint) error {
	result := r.db.Where("id = ? AND shop_id = ?", id, shop).Delete(&types.Product{})
	if result.Error != nil {
		return normalize(result.Error)
	}
	if result.RowsAffected == 0 {
		return types.Missing()
	}
	return nil
}

func (r *Repository) customerQuery(shop uint, f types.CustomerFilter) *gorm.DB {
	q := r.db.Model(&types.Customer{}).Where("shop_id = ?", shop)
	if f.Keyword != "" {
		v := "%" + strings.ToLower(f.Keyword) + "%"
		q = q.Where("LOWER(name) LIKE ? OR phone LIKE ? OR LOWER(email) LIKE ?", v, v, v)
	}
	if f.Phone != "" {
		q = q.Where("phone = ?", f.Phone)
	}
	return q
}
func (r *Repository) ListCustomers(shop uint, f types.CustomerFilter, opt types.ListOptions) ([]types.Customer, types.Pagination, error) {
	return list[types.Customer](r.customerQuery(shop, f), opt, map[string]string{"id": "id", "name": "name", "created_at": "created_at"})
}
func (r *Repository) CustomersAll(shop uint, deleted bool) ([]types.Customer, error) {
	q := r.db
	if deleted {
		q = q.Unscoped()
	}
	rows := []types.Customer{}
	err := q.Where("shop_id = ?", shop).Find(&rows).Error
	return rows, normalize(err)
}
func (r *Repository) GetCustomer(shop, id uint, lock, deleted bool) (types.Customer, error) {
	q := r.db
	if deleted {
		q = q.Unscoped()
	}
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var v types.Customer
	err := q.Where("shop_id = ?", shop).First(&v, id).Error
	return v, normalize(err)
}
func (r *Repository) CreateCustomer(v *types.Customer) error { return normalize(r.db.Create(v).Error) }
func (r *Repository) UpdateCustomer(v *types.Customer, updates map[string]any) error {
	if err := normalize(r.db.Model(&types.Customer{}).Where("id = ? AND shop_id = ?", v.ID, v.ShopID).Updates(updates).Error); err != nil {
		return err
	}
	fresh, err := r.GetCustomer(v.ShopID, v.ID, false, false)
	if err == nil {
		*v = fresh
	}
	return err
}
func (r *Repository) DeleteCustomer(v *types.Customer) error { return normalize(r.db.Delete(v).Error) }
