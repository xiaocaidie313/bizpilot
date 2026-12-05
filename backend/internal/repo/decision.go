package repo

import (
	"bizpilot/internal/types"
	"gorm.io/gorm/clause"
	"time"
)

func (r *Repository) CreateDecision(v *types.DecisionRecord) error {
	return normalize(r.db.Omit("Shop").Create(v).Error)
}

func (r *Repository) DueDecisionReviews(now time.Time, limit int) ([]types.DecisionRecord, error) {
	rows := []types.DecisionRecord{}
	err := r.db.Where("status = ? AND evaluation_due_at <= ?", "executed", now).Order("evaluation_due_at asc, id asc").Limit(limit).Find(&rows).Error
	return rows, normalize(err)
}
func (r *Repository) GetDecision(shop, id uint, lock bool) (types.DecisionRecord, error) {
	q := r.db
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var v types.DecisionRecord
	err := q.Where("shop_id = ? AND id = ?", shop, id).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) ListDecisions(shop, product uint, status string, opt types.ListOptions) ([]types.DecisionRecord, types.Pagination, error) {
	q := r.db.Model(&types.DecisionRecord{}).Where("shop_id = ?", shop)
	if product > 0 {
		q = q.Where("product_id = ?", product)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	return list[types.DecisionRecord](q, opt, idSort)
}
func (r *Repository) UpdateDecision(v *types.DecisionRecord, values map[string]any) error {
	return normalize(r.db.Model(v).Updates(values).Error)
}
func (r *Repository) SaveDecision(v *types.DecisionRecord) error {
	return normalize(r.db.Omit("Shop").Save(v).Error)
}
func (r *Repository) CreateDecisionRevision(v *types.DecisionRevision) error {
	return normalize(r.db.Create(v).Error)
}
func (r *Repository) DecisionRevisions(id uint) ([]types.DecisionRevision, error) {
	v := []types.DecisionRevision{}
	err := r.db.Where("decision_id = ?", id).Order("proposal_version desc").Find(&v).Error
	return v, normalize(err)
}
func (r *Repository) CreateDecisionFeedback(v *types.DecisionFeedback) error {
	return normalize(r.db.Omit("Decision").Create(v).Error)
}
func (r *Repository) DecisionFeedback(shop, id uint) ([]types.DecisionFeedback, error) {
	v := []types.DecisionFeedback{}
	err := r.db.Where("shop_id = ? AND decision_id = ?", shop, id).Order("id desc").Limit(10).Find(&v).Error
	return v, normalize(err)
}
func (r *Repository) GetDecisionFeedback(shop, id uint) (types.DecisionFeedback, error) {
	var v types.DecisionFeedback
	err := r.db.Where("shop_id = ? AND id = ?", shop, id).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) FindDecisionSource(run uint, call string) (*types.DecisionRecord, error) {
	v := []types.DecisionRecord{}
	err := r.db.Where("source_run_id = ? AND source_call_id = ?", run, call).Limit(1).Find(&v).Error
	if err != nil {
		return nil, normalize(err)
	}
	if len(v) == 0 {
		return nil, nil
	}
	return &v[0], nil
}

func (r *Repository) OpportunityDecisions(shop, id uint) ([]types.DecisionRecord, error) {
	rows := []types.DecisionRecord{}
	err := r.db.Where("shop_id = ? AND opportunity_id = ?", shop, id).Order("id desc").Limit(10).Find(&rows).Error
	return rows, normalize(err)
}
