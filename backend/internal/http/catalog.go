package http

import (
	"bizpilot/internal/types"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strings"
)

func (a *API) listShops(c *gin.Context) {
	if e := checkQuery(c, "page", "page_size", "sort", "order"); e != nil {
		fail(c, e)
		return
	}
	q := a.db.WithContext(c.Request.Context()).Model(&types.Shop{}).Where("id IN (SELECT shop_id FROM owner_shops WHERE owner_id IN (SELECT id FROM owners WHERE username = ?))", types.TestOwnerUsername)
	rows := []types.Shop{}
	if e := list(c, q, &rows, map[string]string{"id": "id", "created_at": "created_at", "name": "name"}, "id"); e != nil {
		fail(c, e)
	}
}

type shopInput struct {
	Name        string         `json:"name"`
	Type        types.ShopType `json:"type"`
	Description string         `json:"description"`
}

func (a *API) createShop(c *gin.Context) {
	var in shopInput
	if e := bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	if strings.TrimSpace(in.Name) == "" || (in.Type != types.FoodShop && in.Type != types.ClothingShop) {
		fail(c, bad("name 必填，type 支持 food 或 clothing"))
		return
	}
	a.mutate(c, 201, func(tx *gorm.DB) (any, error) {
		var owner types.Owner
		if e := tx.Where("username = ?", types.TestOwnerUsername).First(&owner).Error; e != nil {
			return nil, e
		}
		s := types.Shop{Name: strings.TrimSpace(in.Name), Type: in.Type, Description: in.Description}
		if e := tx.Create(&s).Error; e != nil {
			return nil, e
		}
		return &s, tx.Model(&owner).Association("Shops").Append(&s)
	})
}
func (a *API) getShop(c *gin.Context) {
	var s types.Shop
	if e := a.db.WithContext(c.Request.Context()).First(&s, shopID(c)).Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, s)
}
func (a *API) patchShop(c *gin.Context) {
	var in struct {
		Name        *string         `json:"name"`
		Type        *types.ShopType `json:"type"`
		Description *string         `json:"description"`
	}
	if e := bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	updates := map[string]any{}
	if in.Name != nil {
		if strings.TrimSpace(*in.Name) == "" {
			fail(c, bad("name 不能为空"))
			return
		}
		updates["name"] = strings.TrimSpace(*in.Name)
	}
	if in.Type != nil {
		if *in.Type != types.FoodShop && *in.Type != types.ClothingShop {
			fail(c, bad("type 无效"))
			return
		}
		updates["type"] = *in.Type
	}
	if in.Description != nil {
		updates["description"] = *in.Description
	}
	if len(updates) == 0 {
		fail(c, bad("没有可更新字段"))
		return
	}
	a.mutate(c, 200, func(tx *gorm.DB) (any, error) {
		var s types.Shop
		if e := tx.Model(&types.Shop{}).Where("id = ?", shopID(c)).Updates(updates).Error; e != nil {
			return nil, e
		}
		e := tx.First(&s, shopID(c)).Error
		return s, e
	})
}

type productInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Price       *int64 `json:"price"`
	Stock       *int   `json:"stock"`
}

func insertProduct(tx *gorm.DB, shop uint, in productInput) (*types.Product, error) {
	if strings.TrimSpace(in.Title) == "" || in.Price == nil || *in.Price < 0 || in.Stock == nil || *in.Stock < 0 || *in.Stock > 1000000000 {
		return nil, bad("title、非负 price 和 stock 必填")
	}
	p := types.Product{ShopID: shop, Title: strings.TrimSpace(in.Title), Description: in.Description, Price: *in.Price, Stock: *in.Stock}
	if e := tx.Create(&p).Error; e != nil {
		return nil, e
	}
	if p.Stock > 0 {
		e := tx.Create(&types.InventoryAdjustment{ShopID: shop, ProductID: p.ID, QuantityDelta: p.Stock, StockAfter: p.Stock, Reason: "initial", Source: "initial", SourceID: p.ID}).Error
		if e != nil {
			return nil, e
		}
	}
	return &p, nil
}
func (a *API) createProduct(c *gin.Context) {
	var in productInput
	if e := bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	a.mutate(c, 201, func(tx *gorm.DB) (any, error) { return insertProduct(tx, shopID(c), in) })
}
func productQuery(c *gin.Context, db *gorm.DB, shop uint) (*gorm.DB, error) {
	q := db.Model(&types.Product{}).Where("shop_id = ?", shop)
	if v := c.Query("keyword"); v != "" {
		q = q.Where("LOWER(title) LIKE ?", "%"+strings.ToLower(v)+"%")
	}
	for _, filter := range []struct{ key, condition string }{{"min_price", "price >= ?"}, {"max_price", "price <= ?"}, {"stock_lte", "stock <= ?"}} {
		if c.Query(filter.key) != "" {
			n, e := queryInt(c, filter.key, 0, 0, 1<<62)
			if e != nil {
				return nil, e
			}
			q = q.Where(filter.condition, n)
		}
	}
	if c.Query("min_price") != "" && c.Query("max_price") != "" {
		min, _ := queryInt(c, "min_price", 0, 0, 1<<62)
		max, _ := queryInt(c, "max_price", 0, 0, 1<<62)
		if min > max {
			return nil, bad("min_price 不能大于 max_price")
		}
	}
	return q, nil
}

var productSort = map[string]string{"id": "id", "title": "title", "price": "price", "stock": "stock", "created_at": "created_at"}

func (a *API) listProducts(c *gin.Context) {
	if e := checkQuery(c, "keyword", "min_price", "max_price", "stock_lte", "page", "page_size", "sort", "order"); e != nil {
		fail(c, e)
		return
	}
	q, e := productQuery(c, a.db.WithContext(c.Request.Context()), shopID(c))
	if e != nil {
		fail(c, e)
		return
	}
	rows := []types.Product{}
	if e = list(c, q, &rows, productSort, "id"); e != nil {
		fail(c, e)
	}
}
func (a *API) getProduct(c *gin.Context) {
	id, e := paramID(c, "product_id")
	if e != nil {
		fail(c, e)
		return
	}
	var p types.Product
	if e = a.db.WithContext(c.Request.Context()).Where("shop_id = ?", shopID(c)).First(&p, id).Error; e != nil {
		fail(c, e)
		return
	}
	ok(c, p)
}
func (a *API) patchProduct(c *gin.Context) {
	id, e := paramID(c, "product_id")
	if e != nil {
		fail(c, e)
		return
	}
	var in struct {
		Title       *string `json:"title"`
		Description *string `json:"description"`
		Price       *int64  `json:"price"`
	}
	if e = bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	updates := map[string]any{}
	if in.Title != nil {
		if strings.TrimSpace(*in.Title) == "" {
			fail(c, bad("title 不能为空"))
			return
		}
		updates["title"] = strings.TrimSpace(*in.Title)
	}
	if in.Description != nil {
		updates["description"] = *in.Description
	}
	if in.Price != nil {
		if *in.Price < 0 {
			fail(c, bad("price 不能为负数"))
			return
		}
		updates["price"] = *in.Price
	}
	if len(updates) == 0 {
		fail(c, bad("没有可更新字段，库存请通过库存调整修改"))
		return
	}
	a.mutate(c, 200, func(tx *gorm.DB) (any, error) {
		var p types.Product
		if e := tx.Where("shop_id = ?", shopID(c)).First(&p, id).Error; e != nil {
			return nil, e
		}
		if e := tx.Model(&p).Updates(updates).Error; e != nil {
			return nil, e
		}
		return p, nil
	})
}
func (a *API) deleteProduct(c *gin.Context) {
	id, e := paramID(c, "product_id")
	if e != nil {
		fail(c, e)
		return
	}
	r := a.db.WithContext(c.Request.Context()).Where("id = ? AND shop_id = ?", id, shopID(c)).Delete(&types.Product{})
	if r.Error != nil {
		fail(c, r.Error)
		return
	}
	if r.RowsAffected == 0 {
		fail(c, missing())
		return
	}
	c.Status(204)
}

type customerInput struct {
	Name    string  `json:"name"`
	Email   *string `json:"email"`
	Phone   *string `json:"phone"`
	Address string  `json:"address"`
}

func insertCustomer(tx *gorm.DB, shop uint, in customerInput) (*types.Customer, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, bad("name 必填")
	}
	v := types.Customer{ShopID: shop, Name: strings.TrimSpace(in.Name), Email: cleanOptional(in.Email), Phone: cleanOptional(in.Phone), Address: in.Address}
	return &v, tx.Create(&v).Error
}
func (a *API) createCustomer(c *gin.Context) {
	var in customerInput
	if e := bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	a.mutate(c, 201, func(tx *gorm.DB) (any, error) { return insertCustomer(tx, shopID(c), in) })
}
func customerQuery(c *gin.Context, db *gorm.DB, shop uint) *gorm.DB {
	q := db.Model(&types.Customer{}).Where("shop_id = ?", shop)
	if v := c.Query("keyword"); v != "" {
		v = "%" + strings.ToLower(v) + "%"
		q = q.Where("LOWER(name) LIKE ? OR phone LIKE ? OR LOWER(email) LIKE ?", v, v, v)
	}
	if v := c.Query("phone"); v != "" {
		q = q.Where("phone = ?", v)
	}
	return q
}

var customerSort = map[string]string{"id": "id", "name": "name", "created_at": "created_at"}

func (a *API) listCustomers(c *gin.Context) {
	if e := checkQuery(c, "keyword", "phone", "page", "page_size", "sort", "order"); e != nil {
		fail(c, e)
		return
	}
	rows := []types.Customer{}
	if e := list(c, customerQuery(c, a.db.WithContext(c.Request.Context()), shopID(c)), &rows, customerSort, "id"); e != nil {
		fail(c, e)
	}
}
func (a *API) findCustomer(c *gin.Context) (types.Customer, error) {
	id, e := paramID(c, "customer_id")
	if e != nil {
		return types.Customer{}, e
	}
	var v types.Customer
	e = a.db.WithContext(c.Request.Context()).Where("shop_id = ?", shopID(c)).First(&v, id).Error
	return v, e
}
func (a *API) getCustomer(c *gin.Context) {
	v, e := a.findCustomer(c)
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, v)
}
func (a *API) patchCustomer(c *gin.Context) {
	v, e := a.findCustomer(c)
	if e != nil {
		fail(c, e)
		return
	}
	var in map[string]json.RawMessage
	if e = bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	updates := map[string]any{}
	for key, raw := range in {
		switch key {
		case "name", "address":
			var value string
			if e = json.Unmarshal(raw, &value); e != nil || string(raw) == "null" {
				fail(c, bad(key+" 必须是字符串"))
				return
			}
			if key == "name" && strings.TrimSpace(value) == "" {
				fail(c, bad("name 不能为空"))
				return
			}
			updates[key] = value
		case "email", "phone":
			var value *string
			if e = json.Unmarshal(raw, &value); e != nil {
				fail(c, bad(key+" 必须是字符串或 null"))
				return
			}
			updates[key] = cleanOptional(value)
		default:
			fail(c, bad("不支持的字段: "+key))
			return
		}
	}
	if len(updates) == 0 {
		fail(c, bad("没有可更新字段"))
		return
	}
	a.mutate(c, 200, func(tx *gorm.DB) (any, error) {
		if e := tx.Model(&v).Updates(updates).Error; e != nil {
			return nil, e
		}
		return v, nil
	})
}
func (a *API) deleteCustomer(c *gin.Context) {
	v, e := a.findCustomer(c)
	if e != nil {
		fail(c, e)
		return
	}
	if e = a.db.WithContext(c.Request.Context()).Delete(&v).Error; e != nil {
		fail(c, e)
		return
	}
	c.Status(204)
}
