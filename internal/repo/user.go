package repo

import (
	"context"
	"time"

	"go.laravel.com/db"

	"neoskin/internal/model"
	models "neoskin/models"
)

// UserRepository 是 users 表的访问层，查询全部走框架的查询构造器。
type UserRepository struct{ base }

// NewUserRepository 构造请求级仓储。
func NewUserRepository(ctx context.Context) *UserRepository {
	return &UserRepository{base{ctx: ctx}}
}

// FindByEmail 按邮箱查用户，未找到返回 (nil, nil)。
func (r *UserRepository) FindByEmail(email string) (*model.User, error) {
	row, err := db.Table("users").WhereEq("email", email).First[models.User](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return mapUser(row), nil
}

// FindByID 按 uid 查用户，未找到返回 (nil, nil)。
func (r *UserRepository) FindByID(uid int) (*model.User, error) {
	row, err := db.Table("users").WhereEq("uid", uid).First[models.User](r.ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return mapUser(row), nil
}

// CountByEmail 统计邮箱重复数（注册/改邮箱校验）。
func (r *UserRepository) CountByEmail(email string) (int, error) {
	return db.Table("users").WhereEq("email", email).Count(r.ctx)
}

// CountByIP 统计同一 IP 的注册数（限制 regs_per_ip）。
func (r *UserRepository) CountByIP(ip string) (int, error) {
	return db.Table("users").WhereEq("ip", ip).Count(r.ctx)
}

// Insert 新建用户（注册/测试/安装用），返回 uid。
func (r *UserRepository) Insert(email, nickname, password, ip string, score int) (int, error) {
	stamp := now()

	uid, err := db.Table("users").InsertGetID(r.ctx, db.Values{
		"email":              email,
		"nickname":           nickname,
		"score":              score,
		"avatar":             0,
		"password":           password,
		"ip":                 ip,
		"permission":         0,
		"last_sign_at":       stamp,
		"register_at":        stamp,
		"verified":           false,
		"verification_token": "",
		"remember_token":     nil,
		"locale":             nil,
		"is_dark_mode":       false,
	})
	if err != nil {
		return 0, err
	}

	return int(uid), nil
}

// DeleteWithPlayers 删除用户及其玩家（测试/删号用）。
func (r *UserRepository) DeleteWithPlayers(uid int) error {
	if _, err := db.Table("players").WhereEq("uid", uid).Delete(r.ctx); err != nil {
		return err
	}

	_, err := db.Table("users").WhereEq("uid", uid).Delete(r.ctx)

	return err
}

// UpdateNickname 修改昵称。
func (r *UserRepository) UpdateNickname(uid int, nickname string) error {
	_, err := db.Table("users").WhereEq("uid", uid).Update(r.ctx, db.Values{"nickname": nickname})

	return err
}

// UpdatePassword 修改密码哈希。
func (r *UserRepository) UpdatePassword(uid int, password string) error {
	_, err := db.Table("users").WhereEq("uid", uid).Update(r.ctx, db.Values{"password": password})

	return err
}

// UpdateRememberToken 写入（轮换）remember_token；token 传空串可吊销所有
// 已记住设备（等价 Laravel cycleRememberToken / 清除）。
func (r *UserRepository) UpdateRememberToken(uid int, token string) error {
	_, err := db.Table("users").WhereEq("uid", uid).Update(r.ctx, db.Values{"remember_token": optional(token)})

	return err
}

// UpdateEmail 修改邮箱并重置验证状态。
func (r *UserRepository) UpdateEmail(uid int, email string) error {
	_, err := db.Table("users").WhereEq("uid", uid).Update(r.ctx, db.Values{
		"email":    email,
		"verified": false,
	})

	return err
}

// UpdateAvatar 设置头像纹理。
func (r *UserRepository) UpdateAvatar(uid, tid int) error {
	_, err := db.Table("users").WhereEq("uid", uid).Update(r.ctx, db.Values{"avatar": tid})

	return err
}

// UpdateDarkMode 切换夜间模式。
func (r *UserRepository) UpdateDarkMode(uid int, dark bool) error {
	_, err := db.Table("users").WhereEq("uid", uid).Update(r.ctx, db.Values{"is_dark_mode": dark})

	return err
}

// UpdateScoreAndSign 签到：同时更新积分与上次签到时间。
func (r *UserRepository) UpdateScoreAndSign(uid, score int, lastSignAt string) error {
	_, err := db.Table("users").WhereEq("uid", uid).Update(r.ctx, db.Values{
		"score":        score,
		"last_sign_at": parseTime(lastSignAt),
	})

	return err
}

// Delete 删除账号及其玩家/衣柜记录。
func (r *UserRepository) Delete(uid int) error {
	if _, err := db.Table("user_closet").WhereEq("user_uid", uid).Delete(r.ctx); err != nil {
		return err
	}
	if _, err := db.Table("players").WhereEq("uid", uid).Delete(r.ctx); err != nil {
		return err
	}

	_, err := db.Table("users").WhereEq("uid", uid).Delete(r.ctx)

	return err
}

// UpdateScore 覆盖积分。
func (r *UserRepository) UpdateScore(uid, score int) error {
	_, err := db.Table("users").WhereEq("uid", uid).Update(r.ctx, db.Values{"score": score})

	return err
}

// UpdatePermission 覆盖权限位。
func (r *UserRepository) UpdatePermission(uid, permission int) error {
	_, err := db.Table("users").WhereEq("uid", uid).Update(r.ctx, db.Values{"permission": permission})

	return err
}

// UpdateVerified 设置邮箱验证状态。
func (r *UserRepository) UpdateVerified(uid int, verified bool) error {
	_, err := db.Table("users").WhereEq("uid", uid).Update(r.ctx, db.Values{"verified": verified})

	return err
}

// AdminCount 后台用户列表的筛选总数。
func (r *UserRepository) AdminCount(q string) (int, error) {
	query := db.Table("users")
	if q != "" {
		pattern := like(q)
		query = query.WhereGroup(func(group *db.Query) *db.Query {
			return group.WhereLike("email", pattern, false).OrWhereLike("nickname", pattern, false)
		})
	}

	return query.Count(r.ctx)
}

// AdminPage 后台用户列表分页（按 uid 倒序）。
func (r *UserRepository) AdminPage(q string, limit, offset int) ([]*model.User, error) {
	query := db.Table("users")
	if q != "" {
		pattern := like(q)
		query = query.WhereGroup(func(group *db.Query) *db.Query {
			return group.WhereLike("email", pattern, false).OrWhereLike("nickname", pattern, false)
		})
	}

	rows, err := query.OrderByDesc("uid").Limit(limit).Offset(offset).Get[models.User](r.ctx)
	if err != nil {
		return nil, err
	}

	users := make([]*model.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, mapUser(row))
	}

	return users, nil
}

// IdsForAudience 按公告受众解析收件人 uid（normal/uid/email/其他=全体）。
func (r *UserRepository) IdsForAudience(receiver string, uid int, email string) ([]int, error) {
	query := db.Table("users")
	switch receiver {
	case "normal":
		query = query.WhereEq("permission", 0)
	case "uid":
		query = query.WhereEq("uid", uid)
	case "email":
		query = query.WhereEq("email", email)
	}

	rows, err := query.OrderBy("uid").Pluck[int](r.ctx, "uid")
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// CountAll 站点统计：用户总数。
func (r *UserRepository) CountAll() (int, error) {
	return db.Table("users").Count(r.ctx)
}

// RegisterTimesSince 返回指定时间之后的注册时间（图表用）。
func (r *UserRepository) RegisterTimesSince(since string) ([]string, error) {
	rows, err := db.Table("users").
		Where("register_at", ">=", parseTime(since)).
		Pluck[time.Time](r.ctx, "register_at")
	if err != nil {
		return nil, err
	}

	result := make([]string, 0, len(rows))
	for _, row := range rows {
		result = append(result, timeText(row))
	}

	return result, nil
}
