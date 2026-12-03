package home

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"

	"go.laravel.com/web"

	"neoskin/internal/i18n"
)

// LangJS 处理 GET /lang/{locale}.js：生成 `blessing.i18n = {...}`。
//
// 语言包来自 resources/lang/<locale>/*.yml 的 front-end 组，与 PHP 端
// /lang/{locale}.js 的产物保持同构（键名、嵌套、不转义 HTML）。
func LangJS(r *web.Request) *web.Response {
	file := r.PathValue("file")
	if !strings.HasSuffix(file, ".js") {
		return web.Abort(http.StatusNotFound)
	}

	locale := i18n.Canonical(strings.TrimSuffix(file, ".js"))
	translator := i18n.New(locale, nil)
	payload := translator.Group("front-end")

	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(payload); err != nil {
		return web.Abort(http.StatusInternalServerError)
	}

	body := "blessing.i18n = " + strings.TrimSpace(buffer.String())

	return web.Text(body).WithHeader("Content-Type", "application/javascript; charset=utf-8")
}
