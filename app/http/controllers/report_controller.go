package controllers

import (
	"go.laravel.com/validation/rule"
	nethttp "net/http"
	"reflect"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/web"

	"neoskin/internal/model"
	"neoskin/internal/repo"
	"neoskin/internal/service"
)

type ReportController struct{}

func NewReportController() *ReportController {
	return &ReportController{}
}

type reportJSON struct {
	ID       int    `json:"id"`
	TID      int    `json:"tid"`
	Uploader int    `json:"uploader"`
	Reporter int    `json:"reporter"`
	Reason   string `json:"reason"`
	Status   int    `json:"status"`
	ReportAt string `json:"report_at"`
}

func toReportJSON(row repo.ReportRow) reportJSON {
	return reportJSON{
		ID: row.ID, TID: row.TID, Uploader: row.Uploader, Reporter: row.Reporter,
		Reason: row.Reason, Status: row.Status, ReportAt: row.ReportAt,
	}
}

// Submit 处理 POST /skinlib/report。
func (r *ReportController) Submit(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}
	if denied := requireVerified(ctx, user, service.NewOption(ctx.Raw())); denied != nil {
		return denied
	}

	// PHP：'tid' => required|exists:textures，'reason' => required。
	vr := vRules(ctx)
	form := struct {
		TID    string `json:"tid"`
		Reason string `json:"reason"`
	}{
		TID:    ctx.Request().Input("tid"),
		Reason: ctx.Request().Input("reason"),
	}
	errs, err := vForm(ctx, &form,
		rule.Field(&form.TID,
			vr.Required("tid"),
			vr.Integer("tid"),
			vr.Exists("tid", "textures", "tid")),
		rule.Field(&form.Reason, vr.Required("reason")),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	tid := ctx.Request().InputInt("tid")
	reason := form.Reason

	textures := repo.NewTextureRepository(ctx.Raw())
	texture, err := textures.FindByTid(tid)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if texture == nil {
		return vFailOne(ctx, "tid", vMsg(ctx, "exists", "tid"))
	}

	reports := repo.NewReportRepository(ctx.Raw())
	if exists, _ := reports.Exists(user.UID, tid); exists {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "skinlib.report.duplicate"),
		})
	}

	options := service.NewOption(ctx.Raw())
	score := options.Int("reporter_score_modification", 0)
	if score < 0 && user.Score < -score {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "skinlib.upload.lack-score"),
		})
	}

	if _, err := reports.Insert(tid, texture.Uploader, user.UID, reason); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	_ = repo.NewUserRepository(ctx.Raw()).UpdateScore(user.UID, user.Score+score)

	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "skinlib.report.success"),
	})
}

// Manage 处理 GET /admin/reports/list、/api/admin/reports。
func (r *ReportController) Manage(ctx httpctx.Context) *web.Response {
	user, resp := requireAdmin(ctx)
	if resp != nil {
		return resp
	}
	_ = user

	page := ctx.Request().InputInt("page", 1)
	if page < 1 {
		page = 1
	}
	const perPage = 9
	reports := repo.NewReportRepository(ctx.Raw())
	total, _ := reports.CountAll()
	rows, err := reports.PageAll(perPage, (page-1)*perPage)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	data := make([]reportJSON, 0, len(rows))
	for _, row := range rows {
		data = append(data, toReportJSON(row))
	}
	return ctx.Response().Json(nethttp.StatusOK, paginatorJSON(ctx, data, total, page, perPage))
}

// Track 处理 GET /api/user/reports：当前用户提交的举报（分页）。
func (r *ReportController) Track(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}

	page := ctx.Request().InputInt("page", 1)
	if page < 1 {
		page = 1
	}
	perPage := ctx.Request().InputInt("per_page", 10)
	if perPage <= 0 {
		perPage = 10
	}
	if perPage > 100 {
		perPage = 100
	}

	reports := repo.NewReportRepository(ctx.Raw())
	total, _ := reports.CountByReporter(user.UID)
	rows, err := reports.PageByReporter(user.UID, perPage, (page-1)*perPage)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	textures := repo.NewTextureRepository(ctx.Raw())
	data := make([]httpctx.Json, 0, len(rows))
	for _, row := range rows {
		name := ""
		if texture, _ := textures.FindByTid(row.TID); texture != nil {
			name = texture.Name
		}
		data = append(data, httpctx.Json{
			"id": row.ID, "tid": row.TID, "texture_name": name, "reason": row.Reason,
			"status": row.Status, "report_at": row.ReportAt,
		})
	}
	return ctx.Response().Json(nethttp.StatusOK, paginatorJSON(ctx, data, total, page, perPage))
}

// Review 处理 PUT /admin/reports/{report}、/api/admin/reports/{report}。
func (r *ReportController) Review(ctx httpctx.Context) *web.Response {
	admin, resp := requireAdmin(ctx)
	if resp != nil {
		return resp
	}

	// PHP：'action' => required|in:delete,ban,reject，先校验再查报告。
	vr := vRules(ctx)
	form := struct {
		Action string `json:"action"`
	}{Action: ctx.Request().Input("action")}
	errs, verr := vForm(ctx, &form,
		rule.Field(&form.Action,
			vr.Required("action"),
			vr.In("action", "delete", "ban", "reject")),
	)
	if verr != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, verr.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	action := form.Action

	reportID := ctx.Request().RouteInt("report")
	reports := repo.NewReportRepository(ctx.Raw())
	report, err := reports.Find(reportID)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if report == nil {
		return ctx.Response().String(nethttp.StatusNotFound, "Not Found")
	}

	options := service.NewOption(ctx.Raw())
	users := repo.NewUserRepository(ctx.Raw())
	textures := repo.NewTextureRepository(ctx.Raw())
	modification := options.Int("reporter_score_modification", 0)
	reward := options.Int("reporter_reward_score", 0)

	if action == "reject" {
		if reporter, _ := users.FindByID(report.Reporter); reporter != nil &&
			modification > 0 && report.Status == repo.ReportPending {
			_ = users.UpdateScore(reporter.UID, reporter.Score-modification)
		}
		_ = reports.UpdateStatus(report.ID, repo.ReportRejected)
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 0, "message": t(ctx, "general.op-success"), "data": httpctx.Json{"status": repo.ReportRejected},
		})
	}

	if action == "delete" {
		texture, _ := textures.FindByTid(report.TID)
		if texture != nil {
			if count, _ := textures.CountByHash(texture.Hash); count <= 1 {
				_ = textureDelete(ctx, texture.Hash)
			}
			_ = textures.DeleteByTid(texture.Tid)
		} else {
			// 纹理已被上传者删除：只返还积分，不给举报奖励
			returnScore(users, options, report)
			_ = reports.UpdateStatus(report.ID, repo.ReportResolved)
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 0, "message": t(ctx, "general.texture-deleted"),
				"data": httpctx.Json{"status": repo.ReportResolved},
			})
		}
	} else if action == "ban" {
		uploader, _ := users.FindByID(report.Uploader)
		if uploader == nil {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "admin.users.operations.non-existent"),
			})
		}
		if admin.Permission <= uploader.Permission {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "admin.users.operations.no-permission"),
			})
		}
		if err := users.UpdatePermission(uploader.UID, model.PermissionBanned); err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
	}

	returnScore(users, options, report)
	if reporter, _ := users.FindByID(report.Reporter); reporter != nil &&
		report.Status == repo.ReportPending && reward != 0 {
		_ = users.UpdateScore(reporter.UID, reporter.Score+reward)
	}
	_ = reports.UpdateStatus(report.ID, repo.ReportResolved)

	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "general.op-success"),
		"data": httpctx.Json{"status": repo.ReportResolved},
	})
}

func returnScore(users *repo.UserRepository,
	options *service.Option, report *repo.ReportRow) {
	modification := options.Int("reporter_score_modification", 0)
	if report.Status != repo.ReportPending || modification >= 0 {
		return
	}
	if reporter, _ := users.FindByID(report.Reporter); reporter != nil {
		_ = users.UpdateScore(reporter.UID, reporter.Score-modification)
	}
}

func paginatorJSON(ctx httpctx.Context, data any, total, page, perPage int) httpctx.Json {
	lastPage := (total + perPage - 1) / perPage
	if lastPage < 1 {
		lastPage = 1
	}
	path := "http://" + ctx.Request().Host() + ctx.Request().Path()
	var from, to any
	count := 0
	if value := reflect.ValueOf(data); value.Kind() == reflect.Slice {
		count = value.Len()
	}
	if count > 0 {
		fromValue := (page-1)*perPage + 1
		from = fromValue
		to = fromValue + count - 1
	}
	return httpctx.Json{
		"current_page": page, "data": data, "first_page_url": pageURL(path, 1),
		"from": from, "last_page": lastPage, "last_page_url": pageURL(path, lastPage),
		"links": paginationLinks(path, page, lastPage), "next_page_url": nextPageURL(path, page, lastPage),
		"path": path, "per_page": perPage, "prev_page_url": prevPageURL(path, page),
		"to": to, "total": total,
	}
}

func requireAdmin(ctx httpctx.Context) (*model.User, *web.Response) {
	user, err := currentUser(ctx)
	if err != nil {
		return nil, ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return nil, ctx.Response().Json(nethttp.StatusUnauthorized,
			httpctx.Json{"message": "Unauthenticated."})
	}
	if !user.IsAdmin() {
		return nil, ctx.Response().String(nethttp.StatusForbidden, "Forbidden")
	}
	return user, nil
}

// requireAdminPage 是后台 HTML 页面的守卫，对应 PHP 的
// `authorize` + `can:admin` 中间件：未登录的浏览器请求重定向到登录页
// （而不是返回 JSON 401），已登录但非管理员返回 403。
func requireAdminPage(ctx httpctx.Context) (*model.User, *web.Response) {
	user, err := currentUser(ctx)
	if err != nil {
		return nil, ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return nil, ctx.Response().Redirect(nethttp.StatusFound, "/auth/login")
	}
	if !user.IsAdmin() {
		return nil, ctx.Response().String(nethttp.StatusForbidden, "Forbidden")
	}
	return user, nil
}
