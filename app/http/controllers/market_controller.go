package controllers

import (
	"context"
	nethttp "net/http"
	"time"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/cache"
	"go.laravel.com/web"

	"neoskin/app/facades"
	"neoskin/internal/plugin"
	"neoskin/internal/service"
)

type MarketController struct{}

func NewMarketController() *MarketController {
	return &MarketController{}
}

const defaultRegistry = "https://plugin.blessing.dreamcraft.eu.org/registry_{lang}.json"

// marketCacheTTL：市场 registry 变化不频繁，缓存 30 分钟，避免每次开页/下载都打远端。
const marketCacheTTL = 30 * time.Minute

func (r *MarketController) manager(ctx httpctx.Context) (*plugin.Manager,
	*service.Option, *web.Response) {
	_, resp := requireAdmin(ctx)
	if resp != nil {
		return nil, nil, resp
	}
	options := service.NewOption(ctx.Raw())
	return plugin.NewManager("", options), options, nil
}

// fetchPackages 读取市场注册表，命中缓存则直接返回（按 registry+lang 缓存 TTL）。
func (r *MarketController) fetchPackages(ctx httpctx.Context, registry, lang string) ([]plugin.MarketPackage, error) {
	raw := ctx.Raw()
	key := "plugins:registry:" + registry + ":" + lang
	return cache.Remember[[]plugin.MarketPackage](raw, key, marketCacheTTL,
		func(_ context.Context) ([]plugin.MarketPackage, error) {
			return plugin.FetchRegistry(registry, lang)
		})
}

// installedTitles 提供 name→title，供 formatUnresolved 把依赖名换成标题。
func installedTitles(manager *plugin.Manager) func(string) string {
	titles := map[string]string{}
	if all, err := manager.All(); err == nil {
		for _, item := range all {
			if item.Manifest.Title != "" {
				titles[item.Manifest.Name] = item.Manifest.Title
			}
		}
	}
	return func(name string) string { return titles[name] }
}

// translateDependency 把 internal/plugin 的翻译回调适配到本请求的 t()。
func translateDependency(ctx httpctx.Context) func(string, map[string]string) string {
	return func(key string, params map[string]string) string {
		flat := make([]string, 0, len(params)*2)
		for k, v := range params {
			flat = append(flat, k, v)
		}
		return t(ctx, key, flat...)
	}
}

// List 处理 GET /admin/plugins/market/list。
func (r *MarketController) List(ctx httpctx.Context) *web.Response {
	manager, options, resp := r.manager(ctx)
	if resp != nil {
		return resp
	}
	registry := options.Get("plugins_registry")
	if registry == "" {
		registry = defaultRegistry
	}
	packages, err := r.fetchPackages(ctx, registry, "zh_CN")
	if err != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "admin.plugins.market.connection-error", "error", err.Error()),
		})
	}

	enabled, err := manager.EnabledVersions()
	if err != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": err.Error(),
		})
	}
	appVersion := facades.Config().GetString("app.version", "6.0.11_patch")

	data := make([]httpctx.Json, 0, len(packages))
	for _, item := range packages {
		installed := any(false)
		canUpdate := false
		if current, _ := manager.Find(item.Name); current != nil {
			installed = current.Manifest.Version
			canUpdate = plugin.VersionGreater(item.Version, current.Manifest.Version)
		}
		// PHP marketData：dependencies.unsatisfied = getUnsatisfied(fakePlugin)。
		unsatisfied := manager.Unsatisfied(item.Require, appVersion, enabled)
		data = append(data, httpctx.Json{
			"name": item.Name, "title": item.Title, "description": item.Description,
			"version": item.Version, "readme": item.Readme,
			"dist":    httpctx.Json{"url": item.Dist.URL},
			"require": item.Require,
			"dependencies": httpctx.Json{
				"all": item.Require, "unsatisfied": unsatisfied,
			},
			"installed": installed, "can_update": canUpdate,
		})
	}
	return ctx.Response().Json(nethttp.StatusOK, data)
}

// Download 处理 POST /admin/plugins/market/download。
func (r *MarketController) Download(ctx httpctx.Context) *web.Response {
	manager, options, resp := r.manager(ctx)
	if resp != nil {
		return resp
	}
	name := ctx.Request().Input("name")
	registry := options.Get("plugins_registry")
	if registry == "" {
		registry = defaultRegistry
	}
	packages, err := r.fetchPackages(ctx, registry, "zh_CN")
	if err != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "admin.plugins.market.connection-error", "error", err.Error()),
		})
	}
	var target *plugin.MarketPackage
	for i := range packages {
		if packages[i].Name == name {
			target = &packages[i]
			break
		}
	}
	if target == nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "admin.plugins.market.non-existent", "plugin", name),
		})
	}

	// PHP download：先算 unsatisfied + conflicts，非空则拒绝安装并返回 reason 列表。
	enabled, err := manager.EnabledVersions()
	if err != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": err.Error(),
		})
	}
	appVersion := facades.Config().GetString("app.version", "6.0.11_patch")
	unsatisfied := manager.Unsatisfied(target.Require, appVersion, enabled)
	conflicts := manager.ConflictsFromEnchants(target.Enchants, enabled)
	if len(unsatisfied) > 0 || len(conflicts) > 0 {
		reason := manager.FormatUnresolved(unsatisfied, conflicts,
			installedTitles(manager), translateDependency(ctx))
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code":    1,
			"message": t(ctx, "admin.plugins.market.unresolved"),
			"data":    httpctx.Json{"reason": reason},
		})
	}

	if err := manager.DownloadPackage(target.Dist.URL); err != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": err.Error(),
		})
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "admin.plugins.market.install-success"),
	})
}
