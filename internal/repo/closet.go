package repo

import (
	"context"
	"time"

	"go.laravel.com/db"

	"neoskin/internal/model"
)

// ClosetRepository 是 user_closet（用户衣柜）的访问层。
//
// user_closet 没有主键，框架的 model 无法表示，因此这里用查询构造器。
type ClosetRepository struct{ base }

// NewClosetRepository 构造请求级仓储。
func NewClosetRepository(ctx context.Context) *ClosetRepository {
	return &ClosetRepository{base{ctx: ctx}}
}

// InCloset 判断用户衣柜里是否有该纹理。
func (r *ClosetRepository) InCloset(uid, tid int) (bool, error) {
	count, err := db.Table("user_closet").
		WhereEq("user_uid", uid).
		WhereEq("texture_tid", tid).
		Count(r.ctx)

	return count > 0, err
}

// Add 把纹理加入衣柜。
func (r *ClosetRepository) Add(uid, tid int, itemName string) error {
	return db.Table("user_closet").Insert(r.ctx, db.Values{
		"user_uid":    uid,
		"texture_tid": tid,
		"item_name":   optional(itemName),
	})
}

// Remove 从衣柜移除纹理。
func (r *ClosetRepository) Remove(uid, tid int) error {
	_, err := db.Table("user_closet").
		WhereEq("user_uid", uid).
		WhereEq("texture_tid", tid).
		Delete(r.ctx)

	return err
}

// Item 是 user_closet 关联行 + 纹理。
type Item struct {
	UserUID    int
	TextureTID int
	ItemName   string
	Texture    model.Texture
}

// closetRow 是连接查询的扫描目标。
type closetRow struct {
	TID        int64     `db:"tid"`
	Name       string    `db:"name"`
	Type       string    `db:"type"`
	Hash       string    `db:"hash"`
	Size       int64     `db:"size"`
	Uploader   int64     `db:"uploader"`
	Public     bool      `db:"public"`
	UploadAt   time.Time `db:"upload_at"`
	Likes      int64     `db:"likes"`
	UserUID    int64     `db:"user_uid"`
	TextureTID int64     `db:"texture_tid"`
	ItemName   *string   `db:"item_name"`
}

func (row closetRow) item() Item {
	return Item{
		UserUID:    int(row.UserUID),
		TextureTID: int(row.TextureTID),
		ItemName:   nullable(row.ItemName),
		Texture: model.Texture{
			Tid:      int(row.TID),
			Name:     row.Name,
			Type:     row.Type,
			Hash:     row.Hash,
			Size:     int(row.Size),
			Uploader: int(row.Uploader),
			Public:   row.Public,
			UploadAt: timeText(row.UploadAt),
			Likes:    int(row.Likes),
		},
	}
}

// categoryFilter 按分类限制纹理类型（披风 / 皮肤）。
func categoryFilter(query *db.Query, category string) *db.Query {
	if category == "cape" {
		return query.WhereEq("t.type", "cape")
	}

	return query.WhereIn("t.type", []string{"steve", "alex"})
}

// closetQuery 构造 textures JOIN user_closet 的筛选查询。
func (r *ClosetRepository) closetQuery(uid int, category, search string) *db.Query {
	query := db.Table("textures as t").
		Join("user_closet as c", "c.texture_tid", "=", "t.tid").
		WhereEq("c.user_uid", uid)
	query = categoryFilter(query, category)
	if search != "" {
		query = query.WhereLike("c.item_name", like(search), false)
	}

	return query
}

// Count 衣柜筛选结果总数。
func (r *ClosetRepository) Count(uid int, category, search string) (int, error) {
	return r.closetQuery(uid, category, search).Count(r.ctx)
}

// Page 衣柜分页（按 tid 倒序）。
func (r *ClosetRepository) Page(uid int, category, search string, limit, offset int) ([]Item, error) {
	rows, err := r.closetQuery(uid, category, search).
		Select("t.tid", "t.name", "t.type", "t.hash", "t.size", "t.uploader", "t.public",
			"t.upload_at", "t.likes", "c.user_uid", "c.texture_tid", "c.item_name").
		OrderByDesc("t.tid").
		Limit(limit).
		Offset(offset).
		Get[closetRow](r.ctx)
	if err != nil {
		return nil, err
	}

	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.item())
	}

	return items, nil
}

// AllIDs 返回衣柜里的全部纹理 tid。
func (r *ClosetRepository) AllIDs(uid int) ([]int, error) {
	return db.Table("user_closet").WhereEq("user_uid", uid).Pluck[int](r.ctx, "texture_tid")
}

// FindItem 返回衣柜里的单条纹理。
func (r *ClosetRepository) FindItem(uid, tid int) (*Item, error) {
	row, err := r.closetQuery(uid, "", "").
		WhereEq("c.texture_tid", tid).
		Select("t.tid", "t.name", "t.type", "t.hash", "t.size", "t.uploader", "t.public",
			"t.upload_at", "t.likes", "c.user_uid", "c.texture_tid", "c.item_name").
		First[closetRow](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	item := row.item()

	return &item, nil
}

// RenameItem 重命名衣柜条目。
func (r *ClosetRepository) RenameItem(uid, tid int, name string) error {
	_, err := db.Table("user_closet").
		WhereEq("user_uid", uid).
		WhereEq("texture_tid", tid).
		Update(r.ctx, db.Values{"item_name": name})

	return err
}

// AllForUser 返回用户的全部衣柜条目（含皮肤与披风），对应 $user->closet。
func (r *ClosetRepository) AllForUser(uid int) ([]Item, error) {
	rows, err := db.Table("textures as t").
		Join("user_closet as c", "c.texture_tid", "=", "t.tid").
		WhereEq("c.user_uid", uid).
		Select("t.tid", "t.name", "t.type", "t.hash", "t.size", "t.uploader", "t.public",
			"t.upload_at", "t.likes", "c.user_uid", "c.texture_tid", "c.item_name").
		OrderByDesc("t.tid").
		Get[closetRow](r.ctx)
	if err != nil {
		return nil, err
	}

	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.item())
	}

	return items, nil
}
