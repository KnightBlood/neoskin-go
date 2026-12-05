package controllers

import (
	"fmt"
	"go.laravel.com/validation/rule"
	nethttp "net/http"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/web"

	"neoskin/internal/model"
	"neoskin/internal/repo"
	"neoskin/internal/service"
)

type AdminPlayersController struct{}

func NewAdminPlayersController() *AdminPlayersController {
	return &AdminPlayersController{}
}

// List 处理 GET /admin/players/list、/api/admin/players。
func (r *AdminPlayersController) List(ctx httpctx.Context) *web.Response {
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
	players := repo.NewPlayerRepository(ctx.Raw())
	total, err := players.AdminCount(q)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	rows, err := players.AdminPage(q, perPage, (page-1)*perPage)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	data := make([]playerJSON, 0, len(rows))
	for _, player := range rows {
		data = append(data, toPlayerJSON(player))
	}
	return ctx.Response().Json(nethttp.StatusOK, paginatorJSON(ctx, data, total, page, perPage))
}

// Name 处理 PUT /admin/players/{player}/name。
func (r *AdminPlayersController) Name(ctx httpctx.Context) *web.Response {
	player, _, resp := r.target(ctx)
	if resp != nil {
		return resp
	}
	options := service.NewOption(ctx.Raw())
	vr := vRules(ctx)
	nameForm := struct {
		PlayerName string `json:"player_name"`
	}{PlayerName: ctx.Request().Input("player_name")}
	// PHP：'player_name' => required|PlayerName|min:..|max:..|unique:players,name。
	// 重名仍沿用既有的 code 1 响应（唯一性在下方单独判断）。
	errs, err := vForm(ctx, &nameForm,
		rule.Field(&nameForm.PlayerName,
			vr.Required("player_name"),
			vr.PlayerName(options, nameForm.PlayerName),
			vr.MinString("player_name", options.Int("player_name_length_min", 3)),
			vr.MaxString("player_name", options.Int("player_name_length_max", 16))),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	name := nameForm.PlayerName
	players := repo.NewPlayerRepository(ctx.Raw())
	if existing, _ := players.FindDetailByName(name); existing != nil && existing.PID != player.PID {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "user.player.rename.repeated"),
		})
	}
	if err := players.UpdateName(player.PID, name); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.players.name.success", "player", name)})
}

// Owner 处理 PUT /admin/players/{player}/owner。
func (r *AdminPlayersController) Owner(ctx httpctx.Context) *web.Response {
	player, _, resp := r.target(ctx)
	if resp != nil {
		return resp
	}
	// PHP：'uid' => required|integer。
	vr := vRules(ctx)
	uidForm := struct {
		UID string `json:"uid"`
	}{UID: ctx.Request().Input("uid")}
	errs, err := vForm(ctx, &uidForm,
		rule.Field(&uidForm.UID, vr.Required("uid"), vr.Integer("uid")),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	uid := ctx.Request().InputInt("uid")
	users := repo.NewUserRepository(ctx.Raw())
	owner, err := users.FindByID(uid)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if owner == nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "admin.users.operations.non-existent"),
		})
	}
	if err := repo.NewPlayerRepository(ctx.Raw()).UpdateOwner(player.PID, uid); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "admin.players.owner.success", "player", player.Name, "user", owner.Nickname),
	})
}

// Texture 处理 PUT /admin/players/{player}/textures。
func (r *AdminPlayersController) Texture(ctx httpctx.Context) *web.Response {
	player, _, resp := r.target(ctx)
	if resp != nil {
		return resp
	}
	// PHP：'tid' => required|integer，'type' => required|in:skin,cape。
	vr := vRules(ctx)
	textureForm := struct {
		TID  string `json:"tid"`
		Type string `json:"type"`
	}{
		TID:  ctx.Request().Input("tid"),
		Type: ctx.Request().Input("type"),
	}
	errs, err := vForm(ctx, &textureForm,
		rule.Field(&textureForm.TID, vr.Required("tid"), vr.Integer("tid")),
		rule.Field(&textureForm.Type, vr.Required("type"), vr.In("type", "skin", "cape")),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	tid := ctx.Request().InputInt("tid")
	textureType := textureForm.Type
	if tid > 0 {
		texture, err := repo.NewTextureRepository(ctx.Raw()).FindByTid(tid)
		if err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		if texture == nil {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "admin.players.textures.non-existent", "tid", fmt.Sprint(tid)),
			})
		}
	}
	tidSkin, tidCape := player.TidSkin, player.TidCape
	if textureType == "skin" {
		tidSkin = tid
	} else {
		tidCape = tid
	}
	if err := repo.NewPlayerRepository(ctx.Raw()).
		UpdateTextures(player.PID, tidSkin, tidCape); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "admin.players.textures.success", "player", player.Name),
	})
}

// Delete 处理 DELETE /admin/players/{player}。
func (r *AdminPlayersController) Delete(ctx httpctx.Context) *web.Response {
	player, _, resp := r.target(ctx)
	if resp != nil {
		return resp
	}
	if err := repo.NewPlayerRepository(ctx.Raw()).Delete(player.PID); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.players.delete.success")})
}

func (r *AdminPlayersController) target(ctx httpctx.Context) (*model.PlayerDetail, *model.User, *web.Response) {
	admin, resp := requireAdmin(ctx)
	if resp != nil {
		return nil, nil, resp
	}
	pid := ctx.Request().RouteInt("player")
	players := repo.NewPlayerRepository(ctx.Raw())
	player, err := players.FindDetailByID(pid)
	if err != nil {
		return nil, nil, ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if player == nil {
		return nil, nil, ctx.Response().String(nethttp.StatusNotFound, "Not Found")
	}
	if player.UID != admin.UID && player.Permission >= admin.Permission {
		return nil, nil, ctx.Response().String(nethttp.StatusForbidden, "Forbidden")
	}
	return player, admin, nil
}
