package repo

import (
	"bizpilot/internal/types"
	"context"
	"database/sql"
	"errors"
	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// Repository 封装 GORM；事务回调获得绑定同一事务的仓储。
type Repository struct{ db *gorm.DB }

func New(db *gorm.DB) *Repository                                 { return &Repository{db: db} }
func (r *Repository) WithContext(ctx context.Context) *Repository { return New(r.db.WithContext(ctx)) }
func (r *Repository) Transaction(fn func(*Repository) error) error {
	return normalize(r.db.Transaction(func(tx *gorm.DB) error { return fn(New(tx)) }))
}
func (r *Repository) ReadSnapshot(fn func(*Repository) error) error {
	return normalize(r.db.Transaction(func(tx *gorm.DB) error { return fn(New(tx)) }, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}))
}
func normalize(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return types.Missing()
	}
	var pg *pgconn.PgError
	var my *mysqldriver.MySQLError
	if (errors.As(err, &pg) && pg.Code == "23505") || (errors.As(err, &my) && my.Number == 1062) {
		return types.Conflict("DUPLICATE_RESOURCE", "资源已存在")
	}
	return err
}
func timeFilter(q *gorm.DB, column string, r types.TimeRange) *gorm.DB {
	if !r.Start.IsZero() {
		q = q.Where(column+" >= ?", r.Start)
	}
	if !r.End.IsZero() {
		q = q.Where(column+" < ?", r.End)
	}
	return q
}
func list[T any](q *gorm.DB, opt types.ListOptions, fields map[string]string) ([]T, types.Pagination, error) {
	rows := []T{}
	p := types.Pagination{Page: opt.Page, Size: opt.Size}
	column, valid := fields[opt.Sort]
	if !valid {
		return rows, p, types.Invalid("不支持的排序字段")
	}
	if opt.Order != "asc" && opt.Order != "desc" {
		return rows, p, types.Invalid("order 只支持 asc 或 desc")
	}
	if err := q.Count(&p.Total).Error; err != nil {
		return rows, p, normalize(err)
	}
	err := q.Order(column + " " + opt.Order).Order("id asc").Limit(int(p.Size)).Offset(int((p.Page - 1) * p.Size)).Find(&rows).Error
	return rows, p, normalize(err)
}

var idSort = map[string]string{"id": "id", "created_at": "created_at"}
