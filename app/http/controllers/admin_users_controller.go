package controllers

import (
	laravelhash "go.laravel.com/hash"
	"go.laravel.com/validation/rule"
	nethttp "net/http"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/web"

	"neoskin/internal/model"
	"neoskin/internal/repo"
)

type AdminUsersController struct{}

func NewAdminUsersController() *AdminUsersController {
	return &AdminUsersController{}
}

// List 处理 GET /admin/users/list、/api/admin/users。
func (r *AdminUsersController) List(ctx httpctx.Context) *web.Response {
	_, resp := requireAdmin(ctx)
	if resp != nil {
		return resp
	}

	q := ctx.Request().Input("q")
	page := ctx.Request().InputInt("page", 1)
	if page < 1 {
		page = 1
	}
	const perPage = 10
	users := repo.NewUserRepository(ctx.Raw())
	total, err := users.AdminCount(q)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	rows, err := users.AdminPage(q, perPage, (page-1)*perPage)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	data := make([]userJSON, 0, len(rows))
	for _, user := range rows {
		data = append(data, toUserJSON(user))
	}

	return ctx.Response().Json(nethttp.StatusOK, paginatorJSON(ctx, data, total, page, perPage))
}

// Email 处理 PUT /admin/users/{user}/email。
func (r *AdminUsersController) Email(ctx httpctx.Context) *web.Response {
	target, _, resp := r.target(ctx)
	if resp != nil {
		return resp
	}

	// PHP：'email' => required|email|Rule::unique('users')->ignore($user)。
	vr := vRules(ctx)
	form := struct {
		Email string `json:"email"`
	}{Email: ctx.Request().Input("email")}
	errs, err := vForm(ctx, &form,
		rule.Field(&form.Email,
			vr.Required("email"),
			vr.Email("email"),
			vr.UniqueIgnoring("email", "users", "email", "uid", target.UID)),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	email := form.Email
	users := repo.NewUserRepository(ctx.Raw())
	if err := users.UpdateEmail(target.UID, email); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.users.operations.email.success")})
}

// Nickname 处理 PUT /admin/users/{user}/nickname。
func (r *AdminUsersController) Nickname(ctx httpctx.Context) *web.Response {
	target, _, resp := r.target(ctx)
	if resp != nil {
		return resp
	}
	// PHP：'nickname' => required|string。
	vr := vRules(ctx)
	form := struct {
		Nickname string `json:"nickname"`
	}{Nickname: ctx.Request().Input("nickname")}
	errs, err := vForm(ctx, &form,
		rule.Field(&form.Nickname, vr.Required("nickname")),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	nickname := form.Nickname
	if err := repo.NewUserRepository(ctx.Raw()).UpdateNickname(target.UID, nickname); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.users.operations.nickname.success", "new", nickname)})
}

// Password 处理 PUT /admin/users/{user}/password。
func (r *AdminUsersController) Password(ctx httpctx.Context) *web.Response {
	target, _, resp := r.target(ctx)
	if resp != nil {
		return resp
	}
	// PHP：'password' => required|string|min:8|max:16。
	vr := vRules(ctx)
	form := struct {
		Password string `json:"password"`
	}{Password: ctx.Request().Input("password")}
	errs, err := vForm(ctx, &form,
		rule.Field(&form.Password,
			vr.Required("password"),
			vr.MinString("password", 8),
			vr.MaxString("password", 16)),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	password := form.Password
	hashed, err := laravelhash.Make(ctx.Raw(), password)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if err := repo.NewUserRepository(ctx.Raw()).UpdatePassword(target.UID, hashed); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.users.operations.password.success")})
}

// Permission 处理 PUT /admin/users/{user}/permission。
func (r *AdminUsersController) Permission(ctx httpctx.Context) *web.Response {
	target, admin, resp := r.target(ctx)
	if resp != nil {
		return resp
	}
	// PHP：'permission' => required|Rule::in([BANNED, NORMAL, ADMIN])。
	vr := vRules(ctx)
	form := struct {
		Permission string `json:"permission"`
	}{Permission: ctx.Request().Input("permission")}
	errs, err := vForm(ctx, &form,
		rule.Field(&form.Permission,
			vr.Required("permission"),
			vr.In("permission", "0", "1", "2")),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	permission := ctx.Request().InputInt("permission", 99)
	if permission == model.PermissionAdmin && admin.Permission < model.PermissionSuper {
		return ctx.Response().String(nethttp.StatusForbidden, "Forbidden")
	}
	if target.UID == admin.UID {
		return ctx.Response().String(nethttp.StatusForbidden, "Forbidden")
	}
	if err := repo.NewUserRepository(ctx.Raw()).UpdatePermission(target.UID, permission); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.users.operations.permission")})
}

// Score 处理 PUT /admin/users/{user}/score。
func (r *AdminUsersController) Score(ctx httpctx.Context) *web.Response {
	target, _, resp := r.target(ctx)
	if resp != nil {
		return resp
	}
	score := ctx.Request().InputInt("score", 0)
	if err := repo.NewUserRepository(ctx.Raw()).UpdateScore(target.UID, score); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.users.operations.score.success")})
}

// Verification 处理 PUT /admin/users/{user}/verification（切换）。
func (r *AdminUsersController) Verification(ctx httpctx.Context) *web.Response {
	target, _, resp := r.target(ctx)
	if resp != nil {
		return resp
	}
	if err := repo.NewUserRepository(ctx.Raw()).UpdateVerified(target.UID, !target.Verified); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.users.operations.verification.success")})
}

// Delete 处理 DELETE /admin/users/{user}。
func (r *AdminUsersController) Delete(ctx httpctx.Context) *web.Response {
	target, _, resp := r.target(ctx)
	if resp != nil {
		return resp
	}
	if err := repo.NewUserRepository(ctx.Raw()).Delete(target.UID); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.users.operations.delete.success")})
}

func (r *AdminUsersController) target(ctx httpctx.Context) (*model.User, *model.User, *web.Response) {
	admin, resp := requireAdmin(ctx)
	if resp != nil {
		return nil, nil, resp
	}

	uid := ctx.Request().RouteInt("user")
	target, err := repo.NewUserRepository(ctx.Raw()).FindByID(uid)
	if err != nil {
		return nil, nil, ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if target == nil {
		return nil, nil, ctx.Response().String(nethttp.StatusNotFound, "Not Found")
	}
	if target.UID != admin.UID && target.Permission >= admin.Permission {
		return nil, nil, ctx.Response().String(nethttp.StatusForbidden, "Forbidden")
	}
	return target, admin, nil
}

var _ = nethttp.StatusOK
