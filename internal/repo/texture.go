package repo

import (
	"context"
	"time"

	"go.laravel.com/db"

	"neoskin/internal/model"
	models "neoskin/models"
)

// TextureRepository 是 textures 表的访问层。
type TextureRepository struct{ base }

// NewTextureRepository 构造请求级仓储。
func NewTextureRepository(ctx context.Context) *TextureRepository {
	return &TextureRepository{base{ctx: ctx}}
}

// FindByTid 按 tid 查纹理，未找到返回 (nil, nil)。
func (r *TextureRepository) FindByTid(tid int) (*model.Texture, error) {
	row, err := db.Table("textures").WhereEq("tid", tid).First[models.Texture](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	texture := mapTexture(row)

	return &texture, nil
}

// FindByHash 按 hash 查纹理（去重/秒传）。
func (r *TextureRepository) FindByHash(hash string) (*model.Texture, error) {
	row, err := db.Table("textures").WhereEq("hash", hash).First[models.Texture](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	texture := mapTexture(row)

	return &texture, nil
}

// DeleteByTid 删除纹理。
func (r *TextureRepository) DeleteByTid(tid int) error {
	_, err := db.Table("textures").WhereEq("tid", tid).Delete(r.ctx)

	return err
}

// Insert 新增纹理（上传/测试用），返回 tid。
func (r *TextureRepository) Insert(name, textureType, hash string, size, uploader int,
	isPublic bool, uploadAt string) (int, error) {
	tid, err := insertID(r.ctx, "textures", "tid", db.Values{
		"name":      name,
		"type":      textureType,
		"hash":      hash,
		"size":      size,
		"uploader":  uploader,
		"public":    publicFlag(isPublic),
		"upload_at": parseTime(uploadAt),
		"likes":     1,
	})
	if err != nil {
		return 0, err
	}

	return int(tid), nil
}

// publicFlag 把 bool 转成 `textures.public` 的整数值。
//
// 该列是 PHP 的 `tinyInteger`（PostgreSQL 里是 int2），不能直接绑 bool。
func publicFlag(isPublic bool) int {
	if isPublic {
		return 1
	}

	return 0
}

// SumSizeByUploader 统计用户已占用的存储空间（score_per_storage）。
func (r *TextureRepository) SumSizeByUploader(uid int) (int, error) {
	return db.Table("textures").WhereEq("uploader", uid).Sum[int](r.ctx, "size")
}

// AddLikes 调整点赞数（delta 可为负）。
func (r *TextureRepository) AddLikes(tid, delta int) error {
	_, err := db.Table("textures").WhereEq("tid", tid).Increment(r.ctx, "likes", delta)

	return err
}

// LibraryRow 是皮肤库列表的一行（纹理 + 上传者昵称）。
type LibraryRow struct {
	TID      int
	Name     string
	Type     string
	Uploader int
	Public   bool
	Likes    int
	Nickname string
}

// libraryRow 是连接查询的扫描目标（nickname 可空）。
type libraryRow struct {
	TID      int64   `db:"tid"`
	Name     string  `db:"name"`
	Type     string  `db:"type"`
	Uploader int64   `db:"uploader"`
	Public   bool    `db:"public"`
	Likes    int64   `db:"likes"`
	Nickname *string `db:"nickname"`
}

// libraryQuery 构造皮肤库的筛选条件（对应 PHP Texture::scopeSearch 系列）。
func (r *TextureRepository) libraryQuery(textureType, keyword string, uploader, viewerUID int, admin bool) *db.Query {
	query := db.Table("textures as t")
	switch textureType {
	case "skin":
		query = query.WhereIn("t.type", []string{"steve", "alex"})
	case "":
	default:
		query = query.WhereEq("t.type", textureType)
	}
	if keyword != "" {
		query = query.WhereLike("t.name", like(keyword), false)
	}
	if uploader > 0 {
		query = query.WhereEq("t.uploader", uploader)
	}
	if !admin {
		if viewerUID > 0 {
			query = query.WhereGroup(func(group *db.Query) *db.Query {
				return group.WhereEq("t.public", true).OrWhereEq("t.uploader", viewerUID)
			})
		} else {
			query = query.WhereEq("t.public", true)
		}
	}

	return query
}

// LibraryCount 皮肤库筛选结果总数。
func (r *TextureRepository) LibraryCount(textureType, keyword string, uploader, viewerUID int, admin bool) (int, error) {
	return r.libraryQuery(textureType, keyword, uploader, viewerUID, admin).Count(r.ctx)
}

// LibraryPage 皮肤库分页（默认按上传时间倒序）。
func (r *TextureRepository) LibraryPage(textureType, keyword, sortBy string, uploader, viewerUID int,
	admin bool, limit, offset int) ([]LibraryRow, error) {
	column := "upload_at"
	switch sortBy {
	case "likes":
		column = "likes"
	case "name":
		column = "name"
	case "tid":
		column = "tid"
	}

	rows, err := r.libraryQuery(textureType, keyword, uploader, viewerUID, admin).
		LeftJoin("users as u", "u.uid", "=", "t.uploader").
		Select("t.tid", "t.name", "t.type", "t.uploader", "t.public", "t.likes", "u.nickname").
		OrderByDesc("t." + column).
		Limit(limit).
		Offset(offset).
		Get[libraryRow](r.ctx)
	if err != nil {
		return nil, err
	}

	result := make([]LibraryRow, 0, len(rows))
	for _, row := range rows {
		result = append(result, LibraryRow{
			TID:      int(row.TID),
			Name:     row.Name,
			Type:     row.Type,
			Uploader: int(row.Uploader),
			Public:   row.Public,
			Likes:    int(row.Likes),
			Nickname: nullable(row.Nickname),
		})
	}

	return result, nil
}

// UpdateName 重命名纹理。
func (r *TextureRepository) UpdateName(tid int, name string) error {
	_, err := db.Table("textures").WhereEq("tid", tid).Update(r.ctx, db.Values{"name": name})

	return err
}

// UpdatePublic 设置公开状态。
func (r *TextureRepository) UpdatePublic(tid int, public bool) error {
	_, err := db.Table("textures").WhereEq("tid", tid).Update(r.ctx, db.Values{"public": publicFlag(public)})

	return err
}

// UpdateType 修改纹理类型（steve/alex/cape）。
func (r *TextureRepository) UpdateType(tid int, textureType string) error {
	_, err := db.Table("textures").WhereEq("tid", tid).Update(r.ctx, db.Values{"type": textureType})

	return err
}

// CountByHash 统计同 hash 的纹理数。
func (r *TextureRepository) CountByHash(hash string) (int, error) {
	return db.Table("textures").WhereEq("hash", hash).Count(r.ctx)
}

// FindPublicOrMine 按 hash 查找「公开或属于本人」的纹理。
func (r *TextureRepository) FindPublicOrMine(hash string, uid int) (*model.Texture, error) {
	row, err := db.Table("textures").
		WhereEq("hash", hash).
		WhereGroup(func(group *db.Query) *db.Query {
			return group.WhereEq("public", true).OrWhereEq("uploader", uid)
		}).
		First[models.Texture](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	texture := mapTexture(row)

	return &texture, nil
}

// CountAll 站点统计：纹理总数。
func (r *TextureRepository) CountAll() (int, error) {
	return db.Table("textures").Count(r.ctx)
}

// SumSize 站点统计：纹理总占用空间。
func (r *TextureRepository) SumSize() (int, error) {
	return db.Table("textures").Sum[int](r.ctx, "size")
}

// UploadTimesSince 返回指定时间之后的上传时间（图表用）。
func (r *TextureRepository) UploadTimesSince(since string) ([]string, error) {
	rows, err := db.Table("textures").
		Where("upload_at", ">=", parseTime(since)).
		Pluck[time.Time](r.ctx, "upload_at")
	if err != nil {
		return nil, err
	}

	result := make([]string, 0, len(rows))
	for _, row := range rows {
		result = append(result, timeText(row))
	}

	return result, nil
}
