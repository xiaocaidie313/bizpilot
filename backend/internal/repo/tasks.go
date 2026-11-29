package repo

import (
	"bizpilot/internal/types"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *Repository) ReserveIdempotency(record *types.IdempotencyRecord) (bool, error) {
	result := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(record)
	return result.RowsAffected > 0, normalize(result.Error)
}
func (r *Repository) LockIdempotency(scope, key string) (types.IdempotencyRecord, error) {
	var v types.IdempotencyRecord
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("scope = ? AND key = ?", scope, key).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) SaveIdempotency(v *types.IdempotencyRecord, updates map[string]any) error {
	return normalize(r.db.Model(v).Updates(updates).Error)
}
func (r *Repository) CreateTask(v *types.DataTask) error { return normalize(r.db.Create(v).Error) }
func (r *Repository) UpdateTask(v *types.DataTask, updates map[string]any) error {
	return normalize(r.db.Model(v).Updates(updates).Error)
}
func (r *Repository) GetTask(shop, id uint, kind string) (types.DataTask, error) {
	var v types.DataTask
	err := r.db.Where("shop_id = ? AND kind = ?", shop, kind).First(&v, id).Error
	return v, normalize(err)
}
func (r *Repository) ListImports(shop uint, f types.TaskFilter, opt types.ListOptions) ([]types.DataTask, types.Pagination, error) {
	q := r.db.Model(&types.DataTask{}).Where("shop_id = ? AND kind = ?", shop, "import")
	if f.Resource != "" {
		q = q.Where("resource = ?", f.Resource)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	return list[types.DataTask](q.Omit("payload", "result"), opt, idSort)
}
func (r *Repository) ListImportErrors(task uint, opt types.ListOptions) ([]types.ImportError, types.Pagination, error) {
	return list[types.ImportError](r.db.Model(&types.ImportError{}).Where("task_id = ?", task), opt, map[string]string{"id": "id", "line": "line"})
}
func (r *Repository) RequeueTasks() error {
	return normalize(r.db.Model(&types.DataTask{}).Where("status = ?", "processing").Update("status", "queued").Error)
}
func (r *Repository) ClaimTask() (types.DataTask, bool, error) {
	var task types.DataTask
	err := r.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("status = ?", "queued").Order("id").Limit(1).Find(&task)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Model(&task).Update("status", "processing").Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return task, false, nil
	}
	return task, err == nil, normalize(err)
}
func (r *Repository) UpsertImportError(v *types.ImportError) error {
	return normalize(r.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "task_id"}, {Name: "line"}}, DoUpdates: clause.AssignmentColumns([]string{"message"})}).Create(v).Error)
}
func (r *Repository) DeleteImportError(task uint, line int) error {
	return normalize(r.db.Where("task_id = ? AND line = ?", task, line).Delete(&types.ImportError{}).Error)
}
func (r *Repository) ReserveReceipt(v *types.ImportReceipt) (bool, error) {
	result := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(v)
	return result.RowsAffected > 0, normalize(result.Error)
}
func (r *Repository) GetReceipt(shop uint, resource, external string) (types.ImportReceipt, error) {
	var v types.ImportReceipt
	err := r.db.Where("shop_id = ? AND resource = ? AND external_id = ?", shop, resource, external).First(&v).Error
	return v, normalize(err)
}
func (r *Repository) SaveReceipt(v *types.ImportReceipt, id uint) error {
	return normalize(r.db.Model(v).Update("resource_id", id).Error)
}
