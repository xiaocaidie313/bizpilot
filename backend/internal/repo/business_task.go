package repo

import (
	"bizpilot/internal/types"
	"context"
	"gorm.io/gorm/clause"
	"time"
)

func (r *Repository) CreateBusinessTask(v *types.BusinessTask) error {
	return normalize(r.db.Omit("Shop", "Product", "SKU").Create(v).Error)
}
func (r *Repository) CreateBusinessPlan(v *types.BusinessPlan) error {
	return normalize(r.db.Omit("Task").Create(v).Error)
}
func (r *Repository) CreateBusinessAction(v *types.BusinessAction) error {
	return normalize(r.db.Omit("Task").Create(v).Error)
}
func (r *Repository) CreateBusinessApproval(v *types.BusinessApproval) error {
	return normalize(r.db.Omit("Action").Create(v).Error)
}
func (r *Repository) CreateBusinessExecution(v *types.BusinessExecution) error {
	return normalize(r.db.Omit("Action", "Scenarios").Create(v).Error)
}
func (r *Repository) CreateBusinessScenario(v *types.BusinessScenario) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) CreateBusinessObservation(v *types.BusinessObservation) error {
	return normalize(r.db.Omit("Task").Create(v).Error)
}
func (r *Repository) UpdateBusinessTask(v *types.BusinessTask, updates map[string]any) error {
	return normalize(r.db.Model(v).Updates(updates).Error)
}
func (r *Repository) UpdateBusinessAction(v *types.BusinessAction, status string) error {
	return normalize(r.db.Model(v).Update("status", status).Error)
}
func (r *Repository) ListBusinessTasks(shop uint, status string, opt types.ListOptions) ([]types.BusinessTask, types.Pagination, error) {
	q := r.db.Model(&types.BusinessTask{}).Where("shop_id = ?", shop)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	return list[types.BusinessTask](q, opt, idSort)
}
func (r *Repository) GetBusinessTask(shop, id uint, lock bool) (types.BusinessTask, error) {
	q := r.db
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var v types.BusinessTask
	err := q.Where("shop_id = ? AND id = ?", shop, id).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) GetBusinessAction(shop, id uint) (types.BusinessAction, error) {
	var v types.BusinessAction
	err := r.db.Where("shop_id = ? AND id = ?", shop, id).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) GetBusinessApproval(action uint) (types.BusinessApproval, error) {
	var v types.BusinessApproval
	err := r.db.Where("action_id = ?", action).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) GetBusinessExecution(action uint) (types.BusinessExecution, error) {
	var v types.BusinessExecution
	err := r.db.Preload("Scenarios").Where("action_id = ?", action).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) GetBusinessObservation(shop, task, id uint) (types.BusinessObservation, error) {
	var v types.BusinessObservation
	err := r.db.Where("shop_id = ? AND task_id = ? AND id = ?", shop, task, id).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) BusinessTaskDetail(shop, id uint) (types.BusinessTaskDetail, error) {
	task, err := r.GetBusinessTask(shop, id, false)
	if err != nil {
		return types.BusinessTaskDetail{}, err
	}
	v := types.BusinessTaskDetail{BusinessTask: task, Plans: []types.BusinessPlan{}, Actions: []types.BusinessAction{}, Approvals: []types.BusinessApproval{}, Executions: []types.BusinessExecution{}, Observations: []types.BusinessObservation{}}
	if err = r.db.Where("task_id = ?", id).Order("version desc").Find(&v.Plans).Error; err != nil {
		return v, normalize(err)
	}
	if err = r.db.Where("task_id = ? AND shop_id = ?", id, shop).Order("id desc").Find(&v.Actions).Error; err != nil {
		return v, normalize(err)
	}
	if err = r.db.Where("task_id = ? AND shop_id = ?", id, shop).Order("id desc").Find(&v.Approvals).Error; err != nil {
		return v, normalize(err)
	}
	if err = r.db.Preload("Scenarios").Where("task_id = ? AND shop_id = ?", id, shop).Order("id desc").Find(&v.Executions).Error; err != nil {
		return v, normalize(err)
	}
	q := r.db.Model(&types.BusinessObservation{}).Where("task_id = ? AND shop_id = ?", id, shop)
	if err = q.Count(&v.ObservationTotal).Error; err != nil {
		return v, normalize(err)
	}
	err = q.Order("id desc").Limit(20).Find(&v.Observations).Error
	return v, normalize(err)
}

// Leases are committed before calculating observations; no long-running work
// or model call is performed while these row locks are held.
func (r *Repository) ClaimBusinessTasks(ctx context.Context, limit int, token string, now time.Time) ([]types.BusinessTask, error) {
	claimed := []types.BusinessTask{}
	err := r.WithContext(ctx).Transaction(func(tx *Repository) error {
		q := tx.db.Where("status = ? AND next_run_at <= ? AND (lease_until IS NULL OR lease_until <= ?)", "observing", now, now).Where("shop_id IN (?)", tx.shopQuery().Select("id"))
		if err := q.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Order("next_run_at asc").Order("id asc").Limit(limit).Find(&claimed).Error; err != nil {
			return normalize(err)
		}
		until := now.Add(2 * time.Minute)
		for i := range claimed {
			if err := tx.UpdateBusinessTask(&claimed[i], map[string]any{"lease_token": token, "lease_until": &until}); err != nil {
				return err
			}
			claimed[i].LeaseToken = token
			claimed[i].LeaseUntil = &until
		}
		return nil
	})
	return claimed, err
}
