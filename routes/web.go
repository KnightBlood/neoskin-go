package routes

import (
	nethttp "net/http"

	"strings"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"neoskin/app/http/controllers"
	httpctx "neoskin/app/http/httpctx"
	oauthmw "neoskin/app/http/middleware"
	"neoskin/handlers/home"
	"neoskin/internal/plugin"
)

// Web 注册浏览器访问的页面与 Web 端 JSON 端点。
//
// 迁移说明：原实现基于 Goravel 的全局中间件 + facades.Route()。这里改为
// laravel-go 的路由器，控制器仍保留 httpctx.Context 签名（通过 httpctx.Handler
// 适配），因此业务逻辑与迁移前逐行等价。
func Web(route *routing.Router, cfg *config.Config) {
	_ = cfg

	homeController := controllers.NewHomeController()
	textures := controllers.NewTextureController()
	ignitionController := controllers.NewIgnitionController()
	oauthController := controllers.NewOAuthController()

	route.Get("/textures/{hash}", httpctx.Handler(textures.Texture))
	route.Get("/csl/textures/{hash}", httpctx.Handler(textures.Texture))
	route.Get("/csl/{player}", httpctx.Handler(textures.PlayerJSON))
	route.Get("/raw/{tid}", httpctx.Handler(textures.Raw))
	route.Get("/avatar/hash/{hash}", httpctx.Handler(textures.AvatarByHash))
	route.Get("/avatar/player/{name}", httpctx.Handler(textures.AvatarByPlayer))
	route.Get("/avatar/user/{uid}", httpctx.Handler(textures.AvatarByUser))
	route.Get("/avatar/{tid}", httpctx.Handler(textures.AvatarByTexture))
	route.Get("/preview/hash/{hash}", httpctx.Handler(textures.PreviewByHash))
	route.Get("/preview/{texture}", httpctx.Handler(textures.Preview))
	route.Any("/.well-known/change-password", httpctx.Handler(func(ctx httpctx.Context) *web.Response {
		return ctx.Response().Redirect(nethttp.StatusFound, "/user/profile")
	}))
	route.Get("/_ignition/health-check", httpctx.Handler(ignitionController.HealthCheck))
	route.Post("/_ignition/execute-solution", httpctx.Handler(ignitionController.ExecuteSolution))
	route.Post("/_ignition/update-config", httpctx.Handler(ignitionController.UpdateConfig))
	route.Post("/oauth/token", httpctx.Handler(oauthController.Token))

	// 语言包：/lang/zh_CN.js → blessing.i18n = {...}
	route.Get("/lang/{file}", home.LangJS).Name("lang.js")

	// Laravel 的 api 中间件组不校验 CSRF；第三方以 Bearer token 调用 /api/* 时
	// 同样不带 CSRF。CSRF 的排除在 bootstrap 里配置 ValidateCSRFToken.Except。
	webGroup := route.Middleware(oauthmw.DetectLocale("zh_CN"), oauthmw.APIThrottle(60))

	webGroup.Group(func(router *routing.Router) {
		router.Get("/", httpctx.Handler(func(ctx httpctx.Context) *web.Response {
			if controllers.FrontendMode() == "next" {
				return ctx.Response().Redirect(nethttp.StatusFound, "/app-next/site/")
			}
			return homeController.Index(ctx)
		}))
		authController := controllers.NewAuthController()
		apiController := controllers.NewApiController()
		userController := controllers.NewUserController()
		playerController := controllers.NewPlayerController()
		closetController := controllers.NewClosetController()
		skinlibController := controllers.NewSkinlibController()
		reportController := controllers.NewReportController()
		adminUsersController := controllers.NewAdminUsersController()
		adminPlayersController := controllers.NewAdminPlayersController()
		adminClosetController := controllers.NewAdminClosetController()
		adminOptionsController := controllers.NewAdminOptionsController()
		translationsController := controllers.NewTranslationsController()
		communicationsController := controllers.NewCommunicationsController()
		notificationController := controllers.NewNotificationController()
		adminController := controllers.NewAdminController()
		pluginController := controllers.NewPluginController()
		marketController := controllers.NewMarketController()
		updateController := controllers.NewUpdateController()
		setupController := controllers.NewSetupController()
		oauthController := controllers.NewOAuthController()
		spaController := controllers.NewSPAController()
		router.Get("/api/bootstrap", httpctx.Handler(spaController.Bootstrap))
		router.Get("/app-next/{mode}", httpctx.Handler(spaController.Shell))
		router.Get("/app-next/{mode}/{path...}", httpctx.Handler(spaController.Shell))
		router.Get("/auth/login", httpctx.Handler(authController.LoginPage))
		router.Post("/auth/login", httpctx.Handler(authController.Login))
		router.Post("/auth/logout", httpctx.Handler(authController.Logout))
		router.Get("/auth/register", httpctx.Handler(authController.RegisterPage))
		router.Post("/auth/register", httpctx.Handler(authController.Register))
		router.Any("/auth/captcha", httpctx.Handler(authController.Captcha))
		router.Get("/auth/forgot", httpctx.Handler(authController.Forgot))
		router.Post("/auth/forgot", httpctx.Handler(authController.HandleForgot))
		router.Get("/auth/reset/{uid}", httpctx.Handler(authController.Reset))
		router.Post("/auth/reset/{uid}", httpctx.Handler(authController.HandleReset))
		router.Get("/auth/verify/{user}", httpctx.Handler(authController.Verify))
		router.Post("/auth/verify/{user}", httpctx.Handler(authController.HandleVerify))
		router.Get("/auth/bind", httpctx.Handler(authController.BindPage))
		router.Post("/auth/bind", httpctx.Handler(authController.Bind))
		router.Post("/user/email-verification", httpctx.Handler(authController.SendVerification))
		router.Get("/setup", httpctx.Handler(setupController.Show))
		router.Any("/setup/database", httpctx.Handler(setupController.Database))
		router.Get("/setup/info", httpctx.Handler(setupController.Info))
		router.Post("/setup/finish", httpctx.Handler(setupController.Finish))
		router.Any("/api", httpctx.Handler(apiController.Root))
		router.Middleware(oauthmw.RequireScopes("User.Read")).Get("/api/user", httpctx.Handler(authController.User))
		router.Middleware(oauthmw.RequireScopes("Player.Read", "Player.ReadWrite")).Get("/api/players", httpctx.Handler(playerController.List))
		router.Middleware(oauthmw.RequireScopes("Player.ReadWrite")).Post("/api/players", httpctx.Handler(playerController.Add))
		router.Middleware(oauthmw.RequireScopes("Player.ReadWrite")).Delete("/api/players/{player}", httpctx.Handler(playerController.Delete))
		router.Middleware(oauthmw.RequireScopes("Player.ReadWrite")).Put("/api/players/{player}/name", httpctx.Handler(playerController.Rename))
		router.Middleware(oauthmw.RequireScopes("Player.ReadWrite")).Put("/api/players/{player}/textures", httpctx.Handler(playerController.SetTextures))
		router.Middleware(oauthmw.RequireScopes("Player.ReadWrite")).Delete("/api/players/{player}/textures", httpctx.Handler(playerController.ClearTextures))
		router.Get("/user/player", httpctx.Handler(userController.PlayerPage))
		router.Get("/user/player/list", httpctx.Handler(playerController.List))
		router.Post("/user/player", httpctx.Handler(playerController.Add))
		router.Delete("/user/player/{player}", httpctx.Handler(playerController.Delete))
		router.Put("/user/player/{player}/name", httpctx.Handler(playerController.Rename))
		router.Put("/user/player/{player}/textures", httpctx.Handler(playerController.SetTextures))
		router.Delete("/user/player/{player}/textures", httpctx.Handler(playerController.ClearTextures))
		router.Middleware(oauthmw.RequireScopes("Closet.Read", "Closet.ReadWrite")).Get("/api/closet", httpctx.Handler(closetController.List))
		router.Middleware(oauthmw.RequireScopes("Closet.Read", "Closet.ReadWrite")).Get("/api/closet/ids", httpctx.Handler(closetController.IDs))
		router.Middleware(oauthmw.RequireScopes("Closet.ReadWrite")).Post("/api/closet", httpctx.Handler(closetController.Add))
		router.Middleware(oauthmw.RequireScopes("Closet.ReadWrite")).Put("/api/closet/{tid}", httpctx.Handler(closetController.Rename))
		router.Middleware(oauthmw.RequireScopes("Closet.ReadWrite")).Delete("/api/closet/{tid}", httpctx.Handler(closetController.Remove))
		router.Get("/user/closet", httpctx.Handler(userController.ClosetPage))
		router.Get("/user/closet/list", httpctx.Handler(closetController.List))
		router.Get("/user/closet/ids", httpctx.Handler(closetController.IDs))
		router.Post("/user/closet", httpctx.Handler(closetController.Add))
		router.Put("/user/closet/{tid}", httpctx.Handler(closetController.Rename))
		router.Delete("/user/closet/{tid}", httpctx.Handler(closetController.Remove))
		router.Get("/skinlib", httpctx.Handler(skinlibController.IndexPage))
		router.Get("/skinlib/list", httpctx.Handler(skinlibController.Library))
		router.Get("/skinlib/info/{texture}", httpctx.Handler(skinlibController.Info))
		router.Get("/skinlib/show/{texture}", httpctx.Handler(skinlibController.ShowPage))
		router.Get("/skinlib/upload", httpctx.Handler(skinlibController.UploadPage))
		router.Get("/texture/{texture}", httpctx.Handler(skinlibController.Info))
		router.Post("/texture", httpctx.Handler(skinlibController.Upload))
		// PHP 皮肤库分组另有 POST /skinlib（与 POST /texture 同一处理器）。
		router.Post("/skinlib", httpctx.Handler(skinlibController.Upload))
		router.Delete("/texture/{texture}", httpctx.Handler(skinlibController.Delete))
		router.Put("/texture/{texture}/name", httpctx.Handler(skinlibController.Rename))
		router.Put("/texture/{texture}/privacy", httpctx.Handler(skinlibController.Privacy))
		router.Put("/texture/{texture}/type", httpctx.Handler(skinlibController.Type))
		router.Post("/skinlib/report", httpctx.Handler(reportController.Submit))
		router.Get("/user/reports", httpctx.Handler(userController.ReportsPage))
		router.Get("/api/user/reports", httpctx.Handler(reportController.Track))
		router.Get("/admin/reports", httpctx.Handler(adminController.ReportsPage))
		router.Get("/admin/reports/list", httpctx.Handler(reportController.Manage))
		router.Middleware(oauthmw.RequireScopes("ReportsManagement.Read", "ReportsManagement.ReadWrite")).Get("/api/admin/reports", httpctx.Handler(reportController.Manage))
		router.Put("/admin/reports/{report}", httpctx.Handler(reportController.Review))
		router.Middleware(oauthmw.RequireScopes("ReportsManagement.ReadWrite")).Put("/api/admin/reports/{report}", httpctx.Handler(reportController.Review))
		router.Get("/admin/users", httpctx.Handler(adminController.UsersPage))
		router.Get("/admin/users/list", httpctx.Handler(adminUsersController.List))
		router.Middleware(oauthmw.RequireScopes("UsersManagement.Read", "UsersManagement.ReadWrite")).Get("/api/admin/users", httpctx.Handler(adminUsersController.List))
		router.Delete("/admin/users/{user}", httpctx.Handler(adminUsersController.Delete))
		router.Middleware(oauthmw.RequireScopes("UsersManagement.ReadWrite")).Delete("/api/admin/users/{user}", httpctx.Handler(adminUsersController.Delete))
		router.Put("/admin/users/{user}/email", httpctx.Handler(adminUsersController.Email))
		router.Middleware(oauthmw.RequireScopes("UsersManagement.ReadWrite")).Put("/api/admin/users/{user}/email", httpctx.Handler(adminUsersController.Email))
		router.Put("/admin/users/{user}/nickname", httpctx.Handler(adminUsersController.Nickname))
		router.Middleware(oauthmw.RequireScopes("UsersManagement.ReadWrite")).Put("/api/admin/users/{user}/nickname", httpctx.Handler(adminUsersController.Nickname))
		router.Put("/admin/users/{user}/password", httpctx.Handler(adminUsersController.Password))
		router.Middleware(oauthmw.RequireScopes("UsersManagement.ReadWrite")).Put("/api/admin/users/{user}/password", httpctx.Handler(adminUsersController.Password))
		router.Put("/admin/users/{user}/permission", httpctx.Handler(adminUsersController.Permission))
		router.Middleware(oauthmw.RequireScopes("UsersManagement.ReadWrite")).Put("/api/admin/users/{user}/permission", httpctx.Handler(adminUsersController.Permission))
		router.Put("/admin/users/{user}/score", httpctx.Handler(adminUsersController.Score))
		router.Middleware(oauthmw.RequireScopes("UsersManagement.ReadWrite")).Put("/api/admin/users/{user}/score", httpctx.Handler(adminUsersController.Score))
		router.Put("/admin/users/{user}/verification", httpctx.Handler(adminUsersController.Verification))
		router.Middleware(oauthmw.RequireScopes("UsersManagement.ReadWrite")).Put("/api/admin/users/{user}/verification", httpctx.Handler(adminUsersController.Verification))
		router.Get("/admin/players", httpctx.Handler(adminController.PlayersPage))
		router.Get("/admin/players/list", httpctx.Handler(adminPlayersController.List))
		router.Middleware(oauthmw.RequireScopes("PlayersManagement.Read", "PlayersManagement.ReadWrite")).Get("/api/admin/players", httpctx.Handler(adminPlayersController.List))
		router.Delete("/admin/players/{player}", httpctx.Handler(adminPlayersController.Delete))
		router.Middleware(oauthmw.RequireScopes("PlayersManagement.ReadWrite")).Delete("/api/admin/players/{player}", httpctx.Handler(adminPlayersController.Delete))
		router.Put("/admin/players/{player}/name", httpctx.Handler(adminPlayersController.Name))
		router.Middleware(oauthmw.RequireScopes("PlayersManagement.ReadWrite")).Put("/api/admin/players/{player}/name", httpctx.Handler(adminPlayersController.Name))
		router.Put("/admin/players/{player}/owner", httpctx.Handler(adminPlayersController.Owner))
		router.Middleware(oauthmw.RequireScopes("PlayersManagement.ReadWrite")).Put("/api/admin/players/{player}/owner", httpctx.Handler(adminPlayersController.Owner))
		router.Put("/admin/players/{player}/textures", httpctx.Handler(adminPlayersController.Texture))
		router.Middleware(oauthmw.RequireScopes("PlayersManagement.ReadWrite")).Put("/api/admin/players/{player}/textures", httpctx.Handler(adminPlayersController.Texture))
		router.Get("/admin/closet/{user}", httpctx.Handler(adminClosetController.List))
		router.Post("/admin/closet/{user}", httpctx.Handler(adminClosetController.Add))
		router.Delete("/admin/closet/{user}", httpctx.Handler(adminClosetController.Remove))
		router.Middleware(oauthmw.RequireScopes("ClosetManagement.Read", "ClosetManagement.ReadWrite")).Get("/api/admin/closet/{user}", httpctx.Handler(adminClosetController.List))
		router.Middleware(oauthmw.RequireScopes("ClosetManagement.ReadWrite")).Post("/api/admin/closet/{user}", httpctx.Handler(adminClosetController.Add))
		router.Middleware(oauthmw.RequireScopes("ClosetManagement.ReadWrite")).Delete("/api/admin/closet/{user}", httpctx.Handler(adminClosetController.Remove))
		// PHP Route::any：POST 由 Page 处理器内部转给保存逻辑，其余方法渲染页面。
		router.Any("/admin/options", httpctx.Handler(adminOptionsController.OptionsPage))
		router.Any("/admin/customize", httpctx.Handler(adminOptionsController.CustomizePage))
		router.Any("/admin/score", httpctx.Handler(adminOptionsController.ScorePage))
		router.Any("/admin/resource", httpctx.Handler(adminOptionsController.ResourcePage))
		router.Get("/admin/i18n", httpctx.Handler(adminController.I18nPage))
		router.Get("/admin/i18n/list", httpctx.Handler(translationsController.List))
		router.Post("/admin/i18n", httpctx.Handler(translationsController.Create))
		router.Put("/admin/i18n/{line}", httpctx.Handler(translationsController.Update))
		router.Delete("/admin/i18n/{line}", httpctx.Handler(translationsController.Delete))
		router.Get("/admin/communications", httpctx.Handler(communicationsController.CommunicationsPage))
		router.Get("/api/admin/communications", httpctx.Handler(communicationsController.Index))
		router.Get("/api/admin/communications/{communication}", httpctx.Handler(communicationsController.Editor))
		router.Post("/admin/communications", httpctx.Handler(communicationsController.Store))
		// Laravel 路由：throttle:90,1 / throttle:30,1。
		router.Middleware(oauthmw.Throttle(90, 60)).Post("/admin/communications/preview", httpctx.Handler(communicationsController.Preview))
		router.Middleware(oauthmw.Throttle(30, 60)).Post("/admin/communications/import", httpctx.Handler(communicationsController.Import))
		router.Put("/admin/communications/{communication}", httpctx.Handler(communicationsController.Update))
		// 说明：`/admin/communications/{id}/withdraw` 与 `/admin/communications/update/{id}`
		// 在 Laravel 里靠“静态段优先”区分，Go 的 ServeMux 则认为二者互相冲突。
		// 这里合并成一条两段式路由，在处理器内按段值分发，URL 与行为保持不变。
		router.Post("/admin/communications/{first}/{second}", httpctx.Handler(func(ctx httpctx.Context) *web.Response {
			if ctx.Request().Route("first") == "update" && ctx.Request().Route("second") != "withdraw" {
				return communicationsController.Update(ctx)
			}
			if ctx.Request().Route("second") == "withdraw" {
				return communicationsController.Withdraw(ctx)
			}
			return ctx.Response().String(nethttp.StatusNotFound, "Not Found")
		}))
		router.Get("/api/user/inbox", httpctx.Handler(notificationController.Inbox))
		router.Get("/api/user/inbox/{id}", httpctx.Handler(notificationController.Message))
		router.Get("/user/inbox", httpctx.Handler(userController.InboxPage))
		router.Get("/user/inbox/{id}", httpctx.Handler(userController.MessagePage))
		router.Middleware(oauthmw.RequireScopes("Notification.Read")).Get("/api/user/notifications", httpctx.Handler(notificationController.Unread))
		router.Get("/admin", httpctx.Handler(func(ctx httpctx.Context) *web.Response {
			if controllers.FrontendMode() == "next" {
				return ctx.Response().Redirect(nethttp.StatusFound, "/app-next/admin/")
			}
			return adminController.IndexPage(ctx)
		}))
		router.Get("/admin/chart", httpctx.Handler(adminController.Chart))
		router.Get("/api/admin/dashboard", httpctx.Handler(adminController.Dashboard))
		router.Any("/api/admin/options/{group}", httpctx.Handler(adminOptionsController.OptionsGroup))
		router.Get("/admin/status", httpctx.Handler(adminController.Status))
		router.Get("/admin/plugins/data", httpctx.Handler(pluginController.Data))
		router.Get("/admin/plugins/manage", httpctx.Handler(adminController.PluginsPage))
		router.Post("/admin/plugins/manage", httpctx.Handler(pluginController.Manage))
		router.Get("/admin/plugins/readme/{name}", httpctx.Handler(pluginController.Readme))
		router.Any("/admin/plugins/config/{name}", httpctx.Handler(pluginController.Config))
		router.Post("/admin/plugins/upload", httpctx.Handler(pluginController.Upload))
		router.Post("/admin/plugins/wget", httpctx.Handler(pluginController.Wget))
		router.Get("/admin/plugins/market", httpctx.Handler(adminController.MarketPage))
		router.Get("/admin/plugins/market/list", httpctx.Handler(marketController.List))
		router.Post("/admin/plugins/market/download", httpctx.Handler(marketController.Download))
		router.Get("/admin/update", httpctx.Handler(updateController.UpdatePage))
		router.Get("/api/admin/update/info", httpctx.Handler(updateController.Show))
		router.Post("/admin/update/download", httpctx.Handler(updateController.Download))
		// Laravel 路由：throttle:6,1 / throttle:3,1。
		router.Middleware(oauthmw.Throttle(6, 60)).Post("/admin/update/upload", httpctx.Handler(updateController.Upload))
		router.Middleware(oauthmw.Throttle(3, 60)).Post("/admin/update/install", httpctx.Handler(updateController.Install))
		router.Get("/user", httpctx.Handler(userController.Index))
		router.Post("/admin/notifications/send", httpctx.Handler(notificationController.Send))
		router.Middleware(oauthmw.RequireScopes("Notification.ReadWrite")).Post("/api/admin/notifications", httpctx.Handler(notificationController.Send))
		router.Post("/user/notifications/{id}", httpctx.Handler(notificationController.Read))
		router.Middleware(oauthmw.RequireScopes("Notification.Read")).Post("/api/user/notifications/{id}", httpctx.Handler(notificationController.Read))
		router.Get("/oauth/scopes", httpctx.Handler(oauthController.Scopes))
		router.Get("/oauth/clients", httpctx.Handler(oauthController.Clients))
		router.Post("/oauth/clients", httpctx.Handler(oauthController.StoreClient))
		router.Put("/oauth/clients/{client_id}", httpctx.Handler(oauthController.UpdateClient))
		router.Delete("/oauth/clients/{client_id}", httpctx.Handler(oauthController.DeleteClient))
		router.Get("/oauth/authorize", httpctx.Handler(oauthController.Authorize))
		router.Post("/oauth/authorize", httpctx.Handler(oauthController.Approve))
		router.Delete("/oauth/authorize", httpctx.Handler(oauthController.Deny))
		router.Get("/oauth/tokens", httpctx.Handler(oauthController.Tokens))
		router.Delete("/oauth/tokens/{token_id}", httpctx.Handler(oauthController.DeleteToken))
		router.Post("/oauth/token/refresh", httpctx.Handler(oauthController.RefreshTransientToken))
		router.Get("/oauth/personal-access-tokens", httpctx.Handler(oauthController.PersonalTokens))
		router.Post("/oauth/personal-access-tokens", httpctx.Handler(oauthController.StorePersonalToken))
		router.Delete("/oauth/personal-access-tokens/{token_id}", httpctx.Handler(oauthController.DeletePersonalToken))
		router.Get("/user/oauth/manage", httpctx.Handler(userController.OAuthPage))
		router.Get("/user/profile", httpctx.Handler(userController.ProfilePage))
		router.Post("/user/profile", httpctx.Handler(userController.HandleProfile))
		router.Post("/user/profile/avatar", httpctx.Handler(userController.SetAvatar))
		router.Get("/user/score-info", httpctx.Handler(userController.ScoreInfo))
		router.Post("/user/sign", httpctx.Handler(userController.Sign))
		router.Put("/user/dark-mode", httpctx.Handler(userController.DarkMode))
	})

	// PHP 的兜底路由 /{player}：把玩家名解析成皮肤元数据。
	//
	// Laravel 允许它和 /api 这类固定路径共存（静态段优先）；Go 的 ServeMux 会
	// 判定冲突，因此改用 fallback：未命中任何路由时再按单段玩家名处理。
	route.Fallback(func(r *web.Request) *web.Response {
		if strings.Contains(strings.Trim(r.URL.Path, "/"), "/") {
			return web.Text("Not Found").WithStatus(nethttp.StatusNotFound)
		}

		return textures.PlayerJSON(httpctx.New(r))
	})

	// 静态资源：/public/* → ./public，/app/* → ./public/app（与旧路由挂载一致）。
	route.Handle("GET /public/{path...}", nethttp.StripPrefix("/public/", nethttp.FileServer(nethttp.Dir("./public"))))
	route.Handle("GET /app/{path...}", nethttp.StripPrefix("/app/", nethttp.FileServer(nethttp.Dir("./public/app"))))
	route.Handle("HEAD /public/{path...}", nethttp.StripPrefix("/public/", nethttp.FileServer(nethttp.Dir("./public"))))
	route.Handle("HEAD /app/{path...}", nethttp.StripPrefix("/app/", nethttp.FileServer(nethttp.Dir("./public/app"))))

	// 与 PHP RouteServiceProvider 一致：核心路由注册完成后派发 ConfigureRoutes，
	// 插件经 Hook::addRoute 注册的回调此时收到路由器；再派发事件给直接监听者。
	plugin.DefaultHook.ApplyRoutes(route)
	plugin.DefaultDispatcher.Dispatch(plugin.Event{
		Name:    plugin.EventConfigureRoutes,
		Payload: route,
	})
}
