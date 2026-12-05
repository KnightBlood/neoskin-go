package repo

import (
	"context"
	"encoding/json"

	"go.laravel.com/db"

	models "neoskin/models"
)

// LanguageLine 是 language_lines 表的一行（text 列存 JSON 翻译）。
type LanguageLine struct {
	ID        int
	Group     string
	Key       string
	Text      string
	CreatedAt string
	UpdatedAt string
}

// LanguageLineRepository 是 language_lines 表的访问层（后台翻译覆盖）。
type LanguageLineRepository struct{ base }

// NewLanguageLineRepository 构造请求级仓储。
func NewLanguageLineRepository(ctx context.Context) *LanguageLineRepository {
	return &LanguageLineRepository{base{ctx: ctx}}
}

// Count 翻译条目总数。
func (r *LanguageLineRepository) Count() (int, error) {
	return db.Table("language_lines").Count(r.ctx)
}

// Page 翻译条目分页（按 id 倒序）。
func (r *LanguageLineRepository) Page(limit, offset int) ([]LanguageLine, error) {
	rows, err := db.Table("language_lines").
		OrderByDesc("id").
		Limit(limit).
		Offset(offset).
		Get[models.LanguageLine](r.ctx)
	if err != nil {
		return nil, err
	}

	result := make([]LanguageLine, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapLanguageLine(row))
	}

	return result, nil
}

// Create 新建一条翻译覆盖。
func (r *LanguageLineRepository) Create(group, key, locale, text string) error {
	encoded, _ := json.Marshal(map[string]string{locale: text})
	stamp := now()

	return db.Table("language_lines").Insert(r.ctx, db.Values{
		"group":      group,
		"key":        key,
		"text":       string(encoded),
		"created_at": stamp,
		"updated_at": stamp,
	})
}

// Find 按 id 查翻译覆盖。
func (r *LanguageLineRepository) Find(id int) (*LanguageLine, error) {
	row, err := db.Table("language_lines").WhereEq("id", id).First[models.LanguageLine](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	line := mapLanguageLine(row)

	return &line, nil
}

// UpdateText 合并写入某 locale 的翻译。
func (r *LanguageLineRepository) UpdateText(id int, locale, text string) error {
	line, err := r.Find(id)
	if err != nil || line == nil {
		return err
	}

	translations := map[string]string{}
	if line.Text != "" {
		_ = json.Unmarshal([]byte(line.Text), &translations)
	}
	translations[locale] = text
	encoded, _ := json.Marshal(translations)

	_, err = db.Table("language_lines").WhereEq("id", id).Update(r.ctx, db.Values{
		"text":       string(encoded),
		"updated_at": now(),
	})

	return err
}

// Delete 删除翻译覆盖。
func (r *LanguageLineRepository) Delete(id int) error {
	_, err := db.Table("language_lines").WhereEq("id", id).Delete(r.ctx)

	return err
}

// Overrides 返回某 locale 的全部数据库覆盖（key 为 "group.key"）。
func (r *LanguageLineRepository) Overrides(locale string) map[string]string {
	result := map[string]string{}

	rows, err := db.Table("language_lines").
		Select("group", "key", "text").
		Get[models.LanguageLine](r.ctx)
	if err != nil {
		return result
	}

	for _, row := range rows {
		if row.Text == "" {
			continue
		}
		translations := map[string]string{}
		if json.Unmarshal([]byte(row.Text), &translations) != nil {
			continue
		}
		if value := translations[locale]; value != "" {
			result[row.Group+"."+row.Key] = value
		}
	}

	return result
}

// mapLanguageLine 把框架模型转换为行结构。
func mapLanguageLine(row models.LanguageLine) LanguageLine {
	return LanguageLine{
		ID:        int(row.ID),
		Group:     row.Group,
		Key:       row.Key,
		Text:      row.Text,
		CreatedAt: timeTextPtr(row.CreatedAt),
		UpdatedAt: timeTextPtr(row.UpdatedAt),
	}
}
