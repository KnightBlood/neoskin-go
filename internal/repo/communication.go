package repo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"go.laravel.com/db"

	models "neoskin/models"
)

const (
	CommunicationAnnouncement = "announcement"
	CommunicationMessage      = "message"
	CommunicationBoth         = "both"
	CommunicationDraft        = "draft"
	CommunicationPublished    = "published"
	CommunicationWithdrawn    = "withdrawn"
)

// CommunicationRow 是 comunications 表的一行（对外保持字符串时间）。
type CommunicationRow struct {
	ID            int
	AuthorID      int
	LegacyKey     string
	DeliveryToken string
	Title         string
	Kind          string
	Status        string
	Locale        string
	Editor        string
	Source        string
	Blocks        string
	Audience      string
	PublishedAt   string
	CreatedAt     string
	UpdatedAt     string
}

// CommunicationRepository 是 communications 表的访问层。
type CommunicationRepository struct{ base }

// NewCommunicationRepository 构造请求级仓储。
func NewCommunicationRepository(ctx context.Context) *CommunicationRepository {
	return &CommunicationRepository{base{ctx: ctx}}
}

// values 把行转换为插入/更新用的列值。
func (row CommunicationRow) values() db.Values {
	return db.Values{
		"author_id":      row.AuthorID,
		"legacy_key":     optional(row.LegacyKey),
		"delivery_token": optional(row.DeliveryToken),
		"title":          row.Title,
		"kind":           row.Kind,
		"status":         row.Status,
		"locale":         row.Locale,
		"editor":         row.Editor,
		"source":         optional(row.Source),
		"blocks":         optional(row.Blocks),
		"audience":       optional(row.Audience),
		"published_at":   parseTimePtr(row.PublishedAt),
		"created_at":     parseTimePtr(row.CreatedAt),
		"updated_at":     parseTimePtr(row.UpdatedAt),
	}
}

// Insert 新建通信，返回自增 id。
func (r *CommunicationRepository) Insert(row CommunicationRow) (int, error) {
	id, err := db.Table("communications").InsertGetID(r.ctx, row.values())
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

// Update 更新通信内容（不含 author/legacy_key/delivery_token）。
func (r *CommunicationRepository) Update(row CommunicationRow) error {
	values := row.values()
	delete(values, "author_id")
	delete(values, "legacy_key")
	delete(values, "delivery_token")
	delete(values, "created_at")

	_, err := db.Table("communications").WhereEq("id", row.ID).Update(r.ctx, values)

	return err
}

// Withdraw 撤回通信。
func (r *CommunicationRepository) Withdraw(id int) error {
	_, err := db.Table("communications").WhereEq("id", id).Update(r.ctx, db.Values{
		"status":     CommunicationWithdrawn,
		"updated_at": now(),
	})

	return err
}

// Find 按 id 查通信。
func (r *CommunicationRepository) Find(id int) (*CommunicationRow, error) {
	row, err := db.Table("communications").WhereEq("id", id).First[models.Communication](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	result := mapCommunication(row)

	return &result, nil
}

// FindLatestAnnouncement 取某语言下最新的一条公告。
func (r *CommunicationRepository) FindLatestAnnouncement(locale string) (*CommunicationRow, error) {
	row, err := db.Table("communications").
		WhereEq("kind", CommunicationAnnouncement).
		WhereEq("locale", locale).
		OrderByDesc("id").
		First[models.Communication](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	result := mapCommunication(row)

	return &result, nil
}

// CountMessages 站内信总数（含 message 与 both）。
func (r *CommunicationRepository) CountMessages() (int, error) {
	return db.Table("communications").
		WhereIn("kind", []string{CommunicationMessage, CommunicationBoth}).
		Count(r.ctx)
}

// PageMessages 站内信分页。
func (r *CommunicationRepository) PageMessages(limit, offset int) ([]CommunicationRow, error) {
	rows, err := db.Table("communications").
		WhereIn("kind", []string{CommunicationMessage, CommunicationBoth}).
		OrderByDesc("id").
		Limit(limit).
		Offset(offset).
		Get[models.Communication](r.ctx)
	if err != nil {
		return nil, err
	}

	result := make([]CommunicationRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapCommunication(row))
	}

	return result, nil
}

// mapCommunication 把框架模型转换为行结构。
func mapCommunication(row models.Communication) CommunicationRow {
	return CommunicationRow{
		ID:            int(row.ID),
		AuthorID:      int(nullableInt64(row.AuthorID)),
		LegacyKey:     nullable(row.LegacyKey),
		DeliveryToken: nullable(row.DeliveryToken),
		Title:         row.Title,
		Kind:          row.Kind,
		Status:        row.Status,
		Locale:        row.Locale,
		Editor:        row.Editor,
		Source:        nullable(row.Source),
		Blocks:        nullable(row.Blocks),
		Audience:      nullable(row.Audience),
		PublishedAt:   timeTextPtr(row.PublishedAt),
		CreatedAt:     timeTextPtr(row.CreatedAt),
		UpdatedAt:     timeTextPtr(row.UpdatedAt),
	}
}

// nullableInt64 把可空 int64 读成 0。
func nullableInt64(value *int64) int64 {
	if value == nil {
		return 0
	}

	return *value
}

// RandomHex 生成指定长度的随机十六进制串。
func RandomHex(length int) string {
	buffer := make([]byte, (length+1)/2)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)[:length]
}

// RandomUUID 生成带连字符的 UUID v4（notifications.id 契约）。
func RandomUUID() string {
	buffer := make([]byte, 16)
	_, _ = rand.Read(buffer)
	buffer[6] = (buffer[6] & 0x0f) | 0x40
	buffer[8] = (buffer[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(buffer)
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" +
		encoded[16:20] + "-" + encoded[20:32]
}

// DeliveryCount 统计某条通信投递的站内信数量（notifications.data.communication_id）。
func (r *CommunicationRepository) DeliveryCount(id int) int {
	count, _ := db.Table("notifications").
		WhereLike("data", like(fmt.Sprintf(`"communication_id":%d`, id)), false).
		Count(r.ctx)

	return count
}

// ReadCount 统计某条通信已读的站内信数量。
func (r *CommunicationRepository) ReadCount(id int) int {
	count, _ := db.Table("notifications").
		WhereLike("data", like(fmt.Sprintf(`"communication_id":%d`, id)), false).
		WhereNotNull("read_at").
		Count(r.ctx)

	return count
}
