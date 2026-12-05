package repo

import (
	"context"
	"encoding/json"

	"go.laravel.com/db"

	models "neoskin/models"
)

const (
	SiteMessageType = "App\\Notifications\\SiteMessage"
	NotifiableType  = "App\\Models\\User"
)

// NotificationRow 是通知列表的一行（data 已解析为 JSON）。
type NotificationRow struct {
	ID        string
	Type      string
	Data      map[string]any
	ReadAt    string
	CreatedAt string
	UpdatedAt string
}

// NotificationRepository 是 notifications 表的访问层（Laravel 通知表）。
type NotificationRepository struct{ base }

// NewNotificationRepository 构造请求级仓储。
func NewNotificationRepository(ctx context.Context) *NotificationRepository {
	return &NotificationRepository{base{ctx: ctx}}
}

// Insert 写入一条站内通知（UUID 主键，直接插入不依赖自增）。
func (r *NotificationRepository) Insert(notifiableID int, data map[string]any, createdAt string) error {
	encoded, _ := json.Marshal(data)
	stamp := parseTime(createdAt)

	return db.Table("notifications").Insert(r.ctx, db.Values{
		"id":              RandomUUID(),
		"type":            SiteMessageType,
		"notifiable_type": NotifiableType,
		"notifiable_id":   notifiableID,
		"data":            string(encoded),
		"read_at":         nil,
		"created_at":      stamp,
		"updated_at":      stamp,
	})
}

// CountByUser 用户的通知总数。
func (r *NotificationRepository) CountByUser(uid int) (int, error) {
	return db.Table("notifications").
		WhereEq("notifiable_type", NotifiableType).
		WhereEq("notifiable_id", uid).
		Count(r.ctx)
}

// CountUnreadByUser 未读数（`whereNull('read_at')->count()`）。
func (r *NotificationRepository) CountUnreadByUser(uid int) (int, error) {
	return db.Table("notifications").
		WhereEq("notifiable_type", NotifiableType).
		WhereEq("notifiable_id", uid).
		WhereNull("read_at").
		Count(r.ctx)
}

// PageByUser 用户通知分页（按 created_at 倒序）。
func (r *NotificationRepository) PageByUser(uid, limit, offset int) ([]NotificationRow, error) {
	rows, err := db.Table("notifications").
		WhereEq("notifiable_type", NotifiableType).
		WhereEq("notifiable_id", uid).
		OrderByDesc("created_at").
		Limit(limit).
		Offset(offset).
		Get[models.Notification](r.ctx)
	if err != nil {
		return nil, err
	}

	result := make([]NotificationRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, notificationRow(row))
	}

	return result, nil
}

// FindByUser 查询用户的单条通知。
func (r *NotificationRepository) FindByUser(uid int, id string) (*NotificationRow, error) {
	row, err := db.Table("notifications").
		WhereEq("notifiable_type", NotifiableType).
		WhereEq("notifiable_id", uid).
		WhereEq("id", id).
		First[models.Notification](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	result := notificationRow(row)

	return &result, nil
}

// MarkRead 标记已读。
func (r *NotificationRepository) MarkRead(uid int, id string) error {
	stamp := now()
	_, err := db.Table("notifications").
		WhereEq("notifiable_type", NotifiableType).
		WhereEq("notifiable_id", uid).
		WhereEq("id", id).
		Update(r.ctx, db.Values{"read_at": stamp, "updated_at": stamp})

	return err
}

// notificationRow 把框架模型转换为列表行。
func notificationRow(row models.Notification) NotificationRow {
	return NotificationRow{
		ID:        row.ID,
		Type:      row.Type,
		Data:      parseJSONMap(row.Data),
		ReadAt:    timeTextPtr(row.ReadAt),
		CreatedAt: timeTextPtr(row.CreatedAt),
		UpdatedAt: timeTextPtr(row.UpdatedAt),
	}
}

func parseJSONMap(raw string) map[string]any {
	result := map[string]any{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &result)
	}
	return result
}
