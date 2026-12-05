package controllers

import (
	"encoding/json"
	"fmt"
	"html/template"
	nethttp "net/http"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/web"

	localeMiddleware "neoskin/app/http/middleware"
	"neoskin/internal/i18n"
	"neoskin/internal/repo"
	"neoskin/internal/service"
	"neoskin/internal/view"
)

// renderAuthPage 渲染 auth-* 页面（登录/注册/找回/绑定/验证）。
func renderAuthPage(ctx httpctx.Context, page, titleKey string,
	extra map[string]any, message, errMessage, nickname string) *web.Response {
	options := service.NewOption(ctx.Raw())
	locale := localeMiddleware.LocaleOf(ctx)
	translator := i18n.New(locale, repo.NewLanguageLineRepository(ctx.Raw()).Overrides(locale))
	siteName := localizedOption(options, "site_name", locale, "NeoSkin")

	extraJSON, _ := json.Marshal(extra)
	data := view.AuthData{
		BaseData:  buildBaseData(ctx, options, locale, siteName),
		Title:     translator.Trans(titleKey),
		Message:   message,
		ExtraJSON: template.JS(extraJSON),
		Error:     errMessage,
		Nickname:  nickname,
	}
	body, err := renderPage(ctx, translator, page, data)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Data(nethttp.StatusOK, "text/html; charset=utf-8", body)
}

// pullFlash 读取并移除 session 中的一次性消息。
func pullFlash(ctx httpctx.Context, key string) string {
	session := ctx.Request().Session()
	if session == nil {
		return ""
	}
	value := session.Pull(key)
	if value == nil {
		return ""
	}
	text := fmt.Sprint(value)
	if text == "<nil>" {
		return ""
	}
	return text
}

// pageOptions 返回 options 服务；数据库不可用时返回带默认值的空配置。
func pageOptions(ctx httpctx.Context) *service.Option {
	return service.NewOption(ctx.Raw())
}
