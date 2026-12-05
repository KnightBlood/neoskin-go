package controllers

import (
	"go.laravel.com/validation/rule"
	"html"
	nethttp "net/http"
	"os"
	"strings"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/web"

	"neoskin/internal/plugin"
	"neoskin/internal/service"
)

type PluginController struct{}

func NewPluginController() *PluginController {
	return &PluginController{}
}

func (r *PluginController) Data(ctx httpctx.Context) *web.Response {
	_, resp := requireAdmin(ctx)
	if resp != nil {
		return resp
	}
	manager := plugin.NewManager("", service.NewOption(ctx.Raw()))
	plugins, err := manager.All()
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	data := make([]httpctx.Json, 0, len(plugins))
	for _, item := range plugins {
		icon := httpctx.Json{"fa": "plug", "faType": "fas", "bg": "navy"}
		if item.Manifest.Enchants != nil {
			if custom, ok := item.Manifest.Enchants["icon"].(map[string]any); ok {
				for key, value := range custom {
					icon[key] = value
				}
			}
		}
		data = append(data, httpctx.Json{
			"name": item.Manifest.Name, "title": item.Manifest.Title,
			"description": item.Manifest.Description, "version": item.Manifest.Version,
			"enabled": item.Enabled, "readme": hasReadme(manager, item),
			"config": false, "icon": icon,
		})
	}
	return ctx.Response().Json(nethttp.StatusOK, data)
}

func (r *PluginController) Manage(ctx httpctx.Context) *web.Response {
	_, resp := requireAdmin(ctx)
	if resp != nil {
		return resp
	}
	manager := plugin.NewManager("", service.NewOption(ctx.Raw()))
	name := ctx.Request().Input("name")
	item, err := manager.Find(name)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if item == nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 1, "message": t(ctx, "admin.plugins.operations.not-found")})
	}
	switch ctx.Request().Input("action") {
	case "enable":
		if err := manager.SetEnabled(name, true); err != nil {
			plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventPluginBootFailed,
				Payload: map[string]any{"name": name, "error": err.Error()}})
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventPluginWasEnabled, Payload: name})
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.plugins.operations.enabled", "plugin", name)})
	case "disable":
		if err := manager.SetEnabled(name, false); err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventPluginWasDisabled, Payload: name})
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.plugins.operations.disabled", "plugin", name)})
	case "delete":
		if err := manager.Delete(name); err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventPluginWasDeleted, Payload: name})
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.plugins.operations.deleted")})
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 1, "message": t(ctx, "admin.invalid-action")})
}

func (r *PluginController) Readme(ctx httpctx.Context) *web.Response {
	_, resp := requireAdmin(ctx)
	if resp != nil {
		return resp
	}
	manager := plugin.NewManager("", service.NewOption(ctx.Raw()))
	content, err := manager.Readme(ctx.Request().Route("name"))
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if content == "" {
		return ctx.Response().String(nethttp.StatusNotFound, "No readme.")
	}
	body := "<!DOCTYPE html><html><body><pre>" + html.EscapeString(content) + "</pre></body></html>"
	return ctx.Response().String(nethttp.StatusOK, body)
}

func (r *PluginController) Config(ctx httpctx.Context) *web.Response {
	return ctx.Response().String(nethttp.StatusNotFound, "No config.")
}

func (r *PluginController) Upload(ctx httpctx.Context) *web.Response {
	_, resp := requireAdmin(ctx)
	if resp != nil {
		return resp
	}
	upload, err := ctx.Request().File("file")
	if err != nil || upload == nil {
		return vFailOne(ctx, "file", vMsg(ctx, "required", "file"))
	}
	manager := plugin.NewManager("", service.NewOption(ctx.Raw()))
	if err := manager.ExtractZip(upload.File()); err != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 1, "message": err.Error()})
	}
	_ = os.Remove(upload.File())
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.plugins.market.install-success")})
}

func (r *PluginController) Wget(ctx httpctx.Context) *web.Response {
	_, resp := requireAdmin(ctx)
	if resp != nil {
		return resp
	}
	// PHP：'url' => required|url。
	vr := vRules(ctx)
	form := struct {
		URL string `json:"url"`
	}{URL: strings.TrimSpace(ctx.Request().Input("url"))}
	errs, verr := vForm(ctx, &form,
		rule.Field(&form.URL, vr.Required("url"), vr.URL("url")),
	)
	if verr != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, verr.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	url := form.URL
	file, err := os.CreateTemp("", "neoskin-plugin-*.zip")
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	path := file.Name()
	_ = file.Close()
	defer os.Remove(path)

	manager := plugin.NewManager("", service.NewOption(ctx.Raw()))
	if err := manager.Download(url, path); err != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 1, "message": err.Error()})
	}
	if err := manager.ExtractZip(path); err != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 1, "message": err.Error()})
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{"code": 0, "message": t(ctx, "admin.plugins.market.install-success")})
}

func hasReadme(manager *plugin.Manager, item plugin.Plugin) bool {
	content, _ := manager.Readme(item.Manifest.Name)
	return content != ""
}
