package http

import (
	"bizpilot/internal/types"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (a *API) createReview(c *gin.Context) {
	id, e := paramID(c, "order_id")
	if e != nil {
		fail(c, e)
		return
	}
	var in struct {
		Rating     int    `json:"rating"`
		Comment    string `json:"comment"`
		CustomerID uint   `json:"customer_id"`
	}
	if e = bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	if in.Rating < 1 || in.Rating > 5 {
		fail(c, bad("rating 必须在 1 到 5 之间"))
		return
	}
	a.mutate(c, 201, func(tx *gorm.DB) (any, error) {
		o, e := loadOrder(tx, shopID(c), id, true)
		if e != nil {
			return nil, e
		}
		if o.CompletedAt == nil {
			return nil, conflict("ORDER_NOT_COMPLETED", "只能评价已成交订单")
		}
		if in.CustomerID != 0 && in.CustomerID != o.CustomerID {
			return nil, bad("customer_id 与订单不一致")
		}
		var count int64
		if e := tx.Unscoped().Model(&types.Review{}).Where("order_id = ?", o.ID).Count(&count).Error; e != nil {
			return nil, e
		}
		if count > 0 {
			return nil, conflict("DUPLICATE_REVIEW", "每单只保留一条评价，内容可通过 PATCH 修正")
		}
		v := types.Review{ShopID: o.ShopID, OrderID: o.ID, CustomerID: o.CustomerID, Rating: in.Rating, Comment: in.Comment}
		return &v, tx.Create(&v).Error
	})
}
func reviewQuery(c *gin.Context, db *gorm.DB, shop uint) (*gorm.DB, error) {
	q := db.Model(&types.Review{}).Where("shop_id = ?", shop)
	r, e := rangeQuery(c, false)
	if e != nil {
		return nil, e
	}
	q = timeFilter(q, "created_at", r)
	for _, key := range []string{"rating", "customer_id", "order_id"} {
		if c.Query(key) != "" {
			max := int64(1 << 62)
			if key == "rating" {
				max = 5
			}
			value, e := queryInt(c, key, 0, 1, max)
			if e != nil {
				return nil, e
			}
			q = q.Where(key+" = ?", value)
		}
	}
	return q, nil
}

var reviewSort = map[string]string{"id": "id", "created_at": "created_at", "rating": "rating"}

func (a *API) listReviews(c *gin.Context) {
	if e := checkQuery(c, "rating", "customer_id", "order_id", "start_at", "end_at", "page", "page_size", "sort", "order"); e != nil {
		fail(c, e)
		return
	}
	q, e := reviewQuery(c, a.db.WithContext(c.Request.Context()), shopID(c))
	if e != nil {
		fail(c, e)
		return
	}
	rows := []types.Review{}
	if e = list(c, q, &rows, reviewSort, "id"); e != nil {
		fail(c, e)
	}
}
func (a *API) findReview(c *gin.Context) (types.Review, error) {
	id, e := paramID(c, "review_id")
	if e != nil {
		return types.Review{}, e
	}
	var v types.Review
	e = a.db.WithContext(c.Request.Context()).Where("shop_id = ?", shopID(c)).First(&v, id).Error
	return v, e
}
func (a *API) getReview(c *gin.Context) {
	v, e := a.findReview(c)
	if e != nil {
		fail(c, e)
		return
	}
	ok(c, v)
}
func (a *API) patchReview(c *gin.Context) {
	v, e := a.findReview(c)
	if e != nil {
		fail(c, e)
		return
	}
	var in struct {
		Rating  *int    `json:"rating"`
		Comment *string `json:"comment"`
	}
	if e = bind(c, &in); e != nil {
		fail(c, e)
		return
	}
	updates := map[string]any{}
	if in.Rating != nil {
		if *in.Rating < 1 || *in.Rating > 5 {
			fail(c, bad("rating 必须在 1 到 5 之间"))
			return
		}
		updates["rating"] = *in.Rating
	}
	if in.Comment != nil {
		updates["comment"] = *in.Comment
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
func (a *API) deleteReview(c *gin.Context) {
	v, e := a.findReview(c)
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
func (a *API) reviewSummary(c *gin.Context) {
	if e := checkQuery(c, "start_at", "end_at", "timezone"); e != nil {
		fail(c, e)
		return
	}
	r, e := rangeQuery(c, true)
	if e != nil {
		fail(c, e)
		return
	}
	rows := []types.Review{}
	if e = timeFilter(a.db.WithContext(c.Request.Context()).Where("shop_id = ?", shopID(c)), "created_at", r).Find(&rows).Error; e != nil {
		fail(c, e)
		return
	}
	distribution := map[int]int{1: 0, 2: 0, 3: 0, 4: 0, 5: 0}
	sum, poor := 0, 0
	for _, v := range rows {
		distribution[v.Rating]++
		sum += v.Rating
		if v.Rating <= 2 {
			poor++
		}
	}
	var avg *float64
	if len(rows) > 0 {
		v := float64(sum) / float64(len(rows))
		avg = &v
	}
	m := analyticsMeta(r)
	m["review_time_basis"] = "评价创建时间"
	m["poor_rating_threshold"] = 2
	c.JSON(200, gin.H{"data": gin.H{"review_count": len(rows), "average_rating": avg, "rating_distribution": distribution, "poor_review_count": poor, "has_data": len(rows) > 0}, "meta": m})
}
