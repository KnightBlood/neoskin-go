package repo

import (
	"context"

	"go.laravel.com/db"

	models "neoskin/models"
)

const (
	ReportPending  = 0
	ReportResolved = 1
	ReportRejected = 2
)

// ReportRow 是 reports 表的一行。
type ReportRow struct {
	ID       int
	TID      int
	Uploader int
	Reporter int
	Reason   string
	Status   int
	ReportAt string
}

// ReportRepository 是 reports 表的访问层（纹理举报）。
type ReportRepository struct{ base }

// NewReportRepository 构造请求级仓储。
func NewReportRepository(ctx context.Context) *ReportRepository {
	return &ReportRepository{base{ctx: ctx}}
}

// Insert 新增举报，返回自增 id。
func (r *ReportRepository) Insert(tid, uploader, reporter int, reason string) (int, error) {
	id, err := db.Table("reports").InsertGetID(r.ctx, db.Values{
		"tid":       tid,
		"uploader":  uploader,
		"reporter":  reporter,
		"reason":    reason,
		"status":    ReportPending,
		"report_at": now(),
	})
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

// Exists 判断用户是否已举报过该纹理。
func (r *ReportRepository) Exists(reporter, tid int) (bool, error) {
	count, err := db.Table("reports").
		WhereEq("reporter", reporter).
		WhereEq("tid", tid).
		Count(r.ctx)

	return count > 0, err
}

// Find 按 id 查举报。
func (r *ReportRepository) Find(id int) (*ReportRow, error) {
	row, err := db.Table("reports").WhereEq("id", id).First[models.Report](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	result := mapReport(row)

	return &result, nil
}

// UpdateStatus 更新举报处理状态。
func (r *ReportRepository) UpdateStatus(id, status int) error {
	_, err := db.Table("reports").WhereEq("id", id).Update(r.ctx, db.Values{"status": status})

	return err
}

// CountByReporter 用户提交的举报总数。
func (r *ReportRepository) CountByReporter(uid int) (int, error) {
	return db.Table("reports").WhereEq("reporter", uid).Count(r.ctx)
}

// PageByReporter 用户的举报分页（按 report_at 倒序）。
func (r *ReportRepository) PageByReporter(uid, limit, offset int) ([]ReportRow, error) {
	return r.page(db.Table("reports").WhereEq("reporter", uid), limit, offset)
}

// CountAll 站点统计：举报总数。
func (r *ReportRepository) CountAll() (int, error) {
	return db.Table("reports").Count(r.ctx)
}

// PageAll 全部举报分页（按 report_at 倒序）。
func (r *ReportRepository) PageAll(limit, offset int) ([]ReportRow, error) {
	return r.page(db.Table("reports"), limit, offset)
}

func (r *ReportRepository) page(query *db.Query, limit, offset int) ([]ReportRow, error) {
	rows, err := query.OrderByDesc("report_at").Limit(limit).Offset(offset).Get[models.Report](r.ctx)
	if err != nil {
		return nil, err
	}

	result := make([]ReportRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapReport(row))
	}

	return result, nil
}

// mapReport 把框架模型转换为行结构。
func mapReport(row models.Report) ReportRow {
	return ReportRow{
		ID:       int(row.ID),
		TID:      int(row.Tid),
		Uploader: int(row.Uploader),
		Reporter: int(row.Reporter),
		Reason:   row.Reason,
		Status:   int(row.Status),
		ReportAt: timeText(row.ReportAt),
	}
}
