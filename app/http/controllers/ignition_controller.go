package controllers

import (
	"encoding/json"
	"go.laravel.com/validation/rule"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/web"

	"neoskin/app/facades"
)

// IgnitionController 对应 spatie/ignition 的三个管理端点。
// 与 .NET 参考实现一致：仅 APP_DEBUG 且 APP_ENV 为 local/development 时启用；
// 没有可执行解决方案注册表，因此 execute-solution 恒返回 404。
type IgnitionController struct{}

func NewIgnitionController() *IgnitionController {
	return &IgnitionController{}
}

func ignitionEnabled() bool {
	if !facades.Config().GetBool("app.debug", false) {
		return false
	}
	env := strings.ToLower(facades.Config().GetString("app.env", "production"))
	return env == "local" || env == "development"
}

// HealthCheck 处理 GET /_ignition/health-check。
func (r *IgnitionController) HealthCheck(ctx httpctx.Context) *web.Response {
	if !ignitionEnabled() {
		return ctx.Response().String(http.StatusForbidden, "Forbidden")
	}
	return ctx.Response().Json(http.StatusOK, httpctx.Json{
		"can_execute_commands": false,
	})
}

// ExecuteSolution 处理 POST /_ignition/execute-solution。
func (r *IgnitionController) ExecuteSolution(ctx httpctx.Context) *web.Response {
	if !ignitionEnabled() {
		return ctx.Response().String(http.StatusForbidden, "Forbidden")
	}
	if strings.TrimSpace(ctx.Request().Input("solution")) == "" {
		return vFailOne(ctx, "solution", vMsg(ctx, "required", "solution"))
	}
	return ctx.Response().Json(http.StatusNotFound, httpctx.Json{
		"message": "Solution could not be found",
	})
}

// UpdateConfig 处理 POST /_ignition/update-config。
func (r *IgnitionController) UpdateConfig(ctx httpctx.Context) *web.Response {
	if !ignitionEnabled() {
		return ctx.Response().String(http.StatusForbidden, "Forbidden")
	}
	// Ignition 的 update-config 请求：theme => required|in，editor => required，
	// hide_solutions => required|boolean。
	vr := vRules(ctx)
	form := struct {
		Theme         string `json:"theme"`
		Editor        string `json:"editor"`
		HideSolutions string `json:"hide_solutions"`
	}{
		Theme:         strings.TrimSpace(ctx.Request().Input("theme")),
		Editor:        strings.TrimSpace(ctx.Request().Input("editor")),
		HideSolutions: ctx.Request().Input("hide_solutions"),
	}
	errs, err := vForm(ctx, &form,
		rule.Field(&form.Theme,
			vr.Required("theme"),
			vr.In("theme", "light", "dark", "auto")),
		rule.Field(&form.Editor, vr.Required("editor")),
		rule.Field(&form.HideSolutions,
			vr.Required("hide_solutions"),
			vr.Boolean("hide_solutions")),
	)
	if err != nil {
		return ctx.Response().String(http.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	theme := form.Theme
	editor := form.Editor
	hideSolutions := form.HideSolutions

	home, err := os.UserHomeDir()
	if err != nil {
		return ctx.Response().Json(http.StatusOK, false)
	}
	payload, _ := json.Marshal(map[string]any{
		"theme": theme, "editor": editor,
		"hide_solutions": parseBoolValue(hideSolutions),
	})
	if err := os.WriteFile(filepath.Join(home, ".ignition.json"), payload, 0o644); err != nil {
		return ctx.Response().Json(http.StatusOK, false)
	}
	return ctx.Response().Json(http.StatusOK, true)
}

func parseBoolValue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}
