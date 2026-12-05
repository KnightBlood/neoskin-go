package repo

import (
	"context"
	"time"

	"go.laravel.com/db"

	"neoskin/internal/model"
	models "neoskin/models"
)

// PlayerRepository 是 players 表的访问层。
type PlayerRepository struct{ base }

// NewPlayerRepository 构造请求级仓储。
func NewPlayerRepository(ctx context.Context) *PlayerRepository {
	return &PlayerRepository{base{ctx: ctx}}
}

// detailRow 是「玩家 + 用户权限」的连接查询结果。
type detailRow struct {
	PID          int64     `db:"pid"`
	UID          int64     `db:"uid"`
	Name         string    `db:"name"`
	TidSkin      int64     `db:"tid_skin"`
	TidCape      int64     `db:"tid_cape"`
	LastModified time.Time `db:"last_modified"`
	Permission   int64     `db:"permission"`
}

func (r detailRow) detail() *model.PlayerDetail {
	return &model.PlayerDetail{
		Player: model.Player{
			PID:          int(r.PID),
			UID:          int(r.UID),
			Name:         r.Name,
			TidSkin:      int(r.TidSkin),
			TidCape:      int(r.TidCape),
			LastModified: timeText(r.LastModified),
		},
		Permission: int(r.Permission),
	}
}

// detailQuery 构造 players JOIN users 的查询（对应 PHP 的
// `Player::where(...)->first()` 加 `$player->user->permission`）。
func (r *PlayerRepository) detailQuery() *db.Query {
	return db.Table("players as p").
		Join("users as u", "u.uid", "=", "p.uid").
		Select("p.pid", "p.uid", "p.name", "p.tid_skin", "p.tid_cape", "p.last_modified", "u.permission")
}

// FindDetailByName 返回玩家 + 所属用户权限（对应 Player::where('name')->firstOrFail）。
func (r *PlayerRepository) FindDetailByName(name string) (*model.PlayerDetail, error) {
	row, err := r.detailQuery().WhereEq("p.name", name).First[detailRow](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return row.detail(), nil
}

// ListByUID 返回用户的全部角色（按 pid 升序）。
func (r *PlayerRepository) ListByUID(uid int) ([]model.Player, error) {
	rows, err := db.Table("players").WhereEq("uid", uid).OrderBy("pid").Get[models.Player](r.ctx)
	if err != nil {
		return nil, err
	}

	players := make([]model.Player, 0, len(rows))
	for _, row := range rows {
		players = append(players, mapPlayer(row))
	}

	return players, nil
}

// Insert 新建玩家（默认 tid_skin=-1；注册流程用 InsertWithSkin(…, 0)）。
func (r *PlayerRepository) Insert(uid int, name string) (int, error) {
	return r.InsertWithSkin(uid, name, -1)
}

// InsertWithSkin 新建玩家并指定 tid_skin。
func (r *PlayerRepository) InsertWithSkin(uid int, name string, tidSkin int) (int, error) {
	pid, err := db.Table("players").InsertGetID(r.ctx, db.Values{
		"uid":           uid,
		"name":          name,
		"tid_skin":      tidSkin,
		"tid_cape":      0,
		"last_modified": now(),
	})
	if err != nil {
		return 0, err
	}

	return int(pid), nil
}

// UpdateTextures 绑定角色皮肤/披风。
func (r *PlayerRepository) UpdateTextures(pid, tidSkin, tidCape int) error {
	_, err := db.Table("players").WhereEq("pid", pid).Update(r.ctx, db.Values{
		"tid_skin":      tidSkin,
		"tid_cape":      tidCape,
		"last_modified": now(),
	})

	return err
}

// Delete 删除角色。
func (r *PlayerRepository) Delete(pid int) error {
	_, err := db.Table("players").WhereEq("pid", pid).Delete(r.ctx)

	return err
}

// CountByUID 统计用户角色数（受 score_per_player 限制）。
func (r *PlayerRepository) CountByUID(uid int) (int, error) {
	return db.Table("players").WhereEq("uid", uid).Count(r.ctx)
}

// FindByID 按 pid 查角色，未找到返回 (nil, nil)。
func (r *PlayerRepository) FindByID(pid int) (*model.Player, error) {
	row, err := db.Table("players").WhereEq("pid", pid).First[models.Player](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	player := mapPlayer(row)

	return &player, nil
}

// UpdateName 修改角色名。
func (r *PlayerRepository) UpdateName(pid int, name string) error {
	_, err := db.Table("players").WhereEq("pid", pid).Update(r.ctx, db.Values{
		"name":          name,
		"last_modified": now(),
	})

	return err
}

// FindDetailByID 按 pid 返回玩家 + 用户权限。
func (r *PlayerRepository) FindDetailByID(pid int) (*model.PlayerDetail, error) {
	row, err := r.detailQuery().WhereEq("p.pid", pid).First[detailRow](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return row.detail(), nil
}

// AdminCount 后台角色列表的筛选总数。
func (r *PlayerRepository) AdminCount(q string) (int, error) {
	query := db.Table("players")
	if q != "" {
		query = query.WhereLike("name", like(q), false)
	}

	return query.Count(r.ctx)
}

// AdminPage 后台角色列表分页（按 pid 倒序）。
func (r *PlayerRepository) AdminPage(q string, limit, offset int) ([]model.Player, error) {
	query := db.Table("players")
	if q != "" {
		query = query.WhereLike("name", like(q), false)
	}

	rows, err := query.OrderByDesc("pid").Limit(limit).Offset(offset).Get[models.Player](r.ctx)
	if err != nil {
		return nil, err
	}

	players := make([]model.Player, 0, len(rows))
	for _, row := range rows {
		players = append(players, mapPlayer(row))
	}

	return players, nil
}

// UpdateOwner 转移角色归属。
func (r *PlayerRepository) UpdateOwner(pid, uid int) error {
	_, err := db.Table("players").WhereEq("pid", pid).Update(r.ctx, db.Values{
		"uid":           uid,
		"last_modified": now(),
	})

	return err
}

// CountAll 站点统计：角色总数。
func (r *PlayerRepository) CountAll() (int, error) {
	return db.Table("players").Count(r.ctx)
}
