package controllers

import (
	"encoding/json"
	"fmt"
	laravelhash "go.laravel.com/hash"
	"go.laravel.com/validation/rule"
	"html/template"
	"math/rand"
	nethttp "net/http"
	"strings"
	"time"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/web"

	localeMiddleware "neoskin/app/http/middleware"
	"neoskin/internal/auth"
	"neoskin/internal/i18n"
	"neoskin/internal/model"
	"neoskin/internal/plugin"
	"neoskin/internal/repo"
	"neoskin/internal/service"
	"neoskin/internal/view"
)

type UserController struct{}

func NewUserController() *UserController {
	return &UserController{}
}

func (r *UserController) current(ctx httpctx.Context) (*model.User, *repo.UserRepository, error) {
	users := repo.NewUserRepository(ctx.Raw())
	user, _, err := auth.CurrentUser(ctx.Raw(), users)
	if err != nil {
		return nil, nil, err
	}

	return user, users, nil
}

// Profile 处理 GET /user/profile（当前返回 JSON；模板接入后替换）。
func (r *UserController) Profile(ctx httpctx.Context) *web.Response {
	user, _, err := r.current(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}

	return ctx.Response().Json(nethttp.StatusOK, toUserJSON(user))
}

// HandleProfile 处理 POST /user/profile（nickname/password/email/delete）。
func (r *UserController) HandleProfile(ctx httpctx.Context) *web.Response {
	user, users, err := r.current(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}

	action := ctx.Request().Input("action")
	vr := vRules(ctx)
	switch action {
	case "nickname":
		nicknameForm := struct {
			Nickname string `json:"new_nickname"`
		}{Nickname: strings.TrimSpace(ctx.Request().Input("new_nickname"))}
		errs, err := vForm(ctx, &nicknameForm,
			rule.Field(&nicknameForm.Nickname, vr.Required("new_nickname")),
		)
		if err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		if len(errs) > 0 {
			return vFailed(ctx, errs)
		}
		nickname := nicknameForm.Nickname
		if err := users.UpdateNickname(user.UID, nickname); err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventUserProfileUpdated,
			Payload: map[string]any{"uid": user.UID, "action": "nickname"}})
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 0, "message": t(ctx, "user.profile.nickname.success", "nickname", nickname),
		})

	case "password":
		// PHP：current_password => required|min:6|max:32；
		//      new_password => required|min:8|max:32。
		passwordForm := struct {
			Current string `json:"current_password"`
			New     string `json:"new_password"`
		}{
			Current: ctx.Request().Input("current_password"),
			New:     ctx.Request().Input("new_password"),
		}
		errs, err := vForm(ctx, &passwordForm,
			rule.Field(&passwordForm.Current,
				vr.Required("current_password"),
				vr.MinString("current_password", 6),
				vr.MaxString("current_password", 32)),
			rule.Field(&passwordForm.New,
				vr.Required("new_password"),
				vr.MinString("new_password", 8),
				vr.MaxString("new_password", 32)),
		)
		if err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		if len(errs) > 0 {
			return vFailed(ctx, errs)
		}
		current := passwordForm.Current
		newPassword := passwordForm.New
		if !laravelhash.Check(current, user.Password) {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "user.profile.password.wrong-password"),
			})
		}
		hashed, err := laravelhash.Make(ctx.Raw(), newPassword)
		if err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		if err := users.UpdatePassword(user.UID, hashed); err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventUserProfileUpdated,
			Payload: map[string]any{"uid": user.UID, "action": "password"}})
		_, _ = auth.Logout(ctx.Raw(), users)
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 0, "message": t(ctx, "user.profile.password.success"),
		})

	case "email":
		// PHP：'email' => required|email，'password' => required|min:6|max:32。
		emailForm := struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}{
			Email:    strings.TrimSpace(ctx.Request().Input("email")),
			Password: ctx.Request().Input("password"),
		}
		errs, err := vForm(ctx, &emailForm,
			rule.Field(&emailForm.Email, vr.Required("email"), vr.Email("email")),
			rule.Field(&emailForm.Password,
				vr.Required("password"),
				vr.MinString("password", 6),
				vr.MaxString("password", 32)),
		)
		if err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		if len(errs) > 0 {
			return vFailed(ctx, errs)
		}
		email := emailForm.Email
		password := emailForm.Password
		// PHP：邮箱已被占用时返回 code 1（不是 422）。
		if count, _ := users.CountByEmail(email); count > 0 {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "user.profile.email.existed"),
			})
		}
		if !laravelhash.Check(password, user.Password) {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "user.profile.email.wrong-password"),
			})
		}
		if err := users.UpdateEmail(user.UID, email); err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventUserProfileUpdated,
			Payload: map[string]any{"uid": user.UID, "action": "email"}})
		_, _ = auth.Logout(ctx.Raw(), users)
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 0, "message": t(ctx, "user.profile.email.success"),
		})

	case "delete":
		// PHP：'password' => required|min:6|max:32，先校验再做管理员判断。
		deleteForm := struct {
			Password string `json:"password"`
		}{Password: ctx.Request().Input("password")}
		errs, err := vForm(ctx, &deleteForm,
			rule.Field(&deleteForm.Password,
				vr.Required("password"),
				vr.MinString("password", 6),
				vr.MaxString("password", 32)),
		)
		if err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		if len(errs) > 0 {
			return vFailed(ctx, errs)
		}
		password := deleteForm.Password
		if user.IsAdmin() {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "user.profile.delete.admin"),
			})
		}
		if !laravelhash.Check(password, user.Password) {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "user.profile.delete.wrong-password"),
			})
		}
		if err := users.Delete(user.UID); err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		_, _ = auth.Logout(ctx.Raw(), users)
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 0, "message": t(ctx, "user.profile.delete.success"),
		})
	}

	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 1, "message": t(ctx, "general.illegal-parameters"),
	})
}

// SetAvatar 处理 POST /user/profile/avatar。
func (r *UserController) SetAvatar(ctx httpctx.Context) *web.Response {
	user, users, err := r.current(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}

	// PHP：'tid' => required|integer。
	tidForm := struct {
		TID string `json:"tid"`
	}{TID: ctx.Request().Input("tid")}
	vr := vRules(ctx)
	errs, err := vForm(ctx, &tidForm,
		rule.Field(&tidForm.TID, vr.Required("tid"), vr.Integer("tid")),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	tid := ctx.Request().InputInt("tid")

	textures := repo.NewTextureRepository(ctx.Raw())
	if tid > 0 {
		texture, err := textures.FindByTid(tid)
		if err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
		if texture == nil {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "skinlib.non-existent"),
			})
		}
		if texture.Type == "cape" {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "user.profile.avatar.wrong-type"),
			})
		}
		if !texture.Public && texture.Uploader != user.UID && !user.IsAdmin() {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "skinlib.show.private"),
			})
		}
	}

	if err := users.UpdateAvatar(user.UID, tid); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "user.profile.avatar.success"),
	})
}

// ScoreInfo 处理 GET /user/score-info。
func (r *UserController) ScoreInfo(ctx httpctx.Context) *web.Response {
	user, _, err := r.current(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}

	options := service.NewOption(ctx.Raw())
	players := repo.NewPlayerRepository(ctx.Raw())
	textures := repo.NewTextureRepository(ctx.Raw())
	playerCount, _ := players.CountByUID(user.UID)
	storage, _ := textures.SumSizeByUploader(user.UID)

	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"user": httpctx.Json{
			"score":      user.Score,
			"lastSignAt": user.LastSignAt,
		},
		"rate": httpctx.Json{
			"storage": options.Int("score_per_storage", 0),
			"players": options.Int("score_per_player", 0),
		},
		"usage": httpctx.Json{
			"players": playerCount,
			"storage": storage,
		},
		"signAfterZero": options.Bool("sign_after_zero", false),
		"signGapTime":   options.Int("sign_gap_time", 24),
	})
}

// Sign 处理 POST /user/sign。
func (r *UserController) Sign(ctx httpctx.Context) *web.Response {
	user, users, err := r.current(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}

	options := service.NewOption(ctx.Raw())

	location, _ := time.LoadLocation("Asia/Shanghai")
	layout := "2006-01-02 15:04:05"
	now := time.Now().In(location)
	last, _ := time.ParseInLocation(layout, user.LastSignAt, location)
	canSign := last.IsZero()
	if !canSign {
		if options.Bool("sign_after_zero", false) {
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
			canSign = last.Before(today)
		} else {
			gap := time.Duration(options.Int("sign_gap_time", 24)) * time.Hour
			canSign = !now.Before(last.Add(gap))
		}
	}
	if !canSign {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": "",
		})
	}

	minScore, maxScore := 10, 100
	if parts := strings.Split(options.Get("sign_score"), ","); len(parts) == 2 {
		_, _ = fmt.Sscan(parts[0], &minScore)
		_, _ = fmt.Sscan(parts[1], &maxScore)
	}
	if maxScore < minScore {
		maxScore = minScore
	}
	acquired := minScore + rand.Intn(maxScore-minScore+1)
	score := user.Score + acquired
	if err := users.UpdateScoreAndSign(user.UID, score, now.Format(layout)); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "user.sign-success", "score", fmt.Sprint(acquired)),
		"data": httpctx.Json{"score": score},
	})
}

// DarkMode 处理 PUT /user/dark-mode（切换）。
func (r *UserController) DarkMode(ctx httpctx.Context) *web.Response {
	user, users, err := r.current(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}

	if err := users.UpdateDarkMode(user.UID, !user.DarkMode); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	return ctx.Response().String(nethttp.StatusNoContent, "")
}

func toUserJSON(user *model.User) userJSON {
	return userJSON{
		UID: user.UID, Email: user.Email, Nickname: user.Nickname, Locale: user.Locale,
		Score: user.Score, Avatar: user.Avatar, IP: user.IP, DarkMode: user.DarkMode,
		Permission: user.Permission, LastSignAt: user.LastSignAt,
		RegisterAt: user.RegisterAt, Verified: user.Verified, Verification: user.Verification,
	}
}

// Index 处理 GET /user：用户中心仪表盘。
func (r *UserController) Index(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Redirect(nethttp.StatusFound, "/auth/login")
	}

	options := service.NewOption(ctx.Raw())
	locale := localeMiddleware.LocaleOf(ctx)
	translator := i18n.New(locale, repo.NewLanguageLineRepository(ctx.Raw()).Overrides(locale))
	siteName := localizedOption(options, "site_name", locale, "NeoSkin")

	navbarColor := options.Get("navbar_color")
	if navbarColor == "" {
		navbarColor = "cyan"
	}
	sidebarColor := options.Get("sidebar_color")
	if sidebarColor == "" {
		sidebarColor = "dark-maroon"
	}
	if user.DarkMode {
		sidebarColor = strings.ReplaceAll(sidebarColor, "light", "dark")
	}

	current := strings.Trim(ctx.Request().Path(), "/")
	item := func(titleKey, link, icon string) view.MenuItem {
		return view.MenuItem{
			Title: translator.Trans(titleKey), Link: "/" + link, Icon: icon,
			Active: current == link || strings.HasPrefix(current, link+"/"),
		}
	}
	menu := []view.MenuItem{
		item("general.dashboard", "user", "fa-tachometer-alt"),
		{Title: "站内信", Link: "/user/inbox", Icon: "fa-envelope",
			Active: strings.HasPrefix(current, "user/inbox")},
		item("general.my-closet", "user/closet", "fa-star"),
		item("general.player-manage", "user/player", "fa-users"),
		item("general.my-reports", "user/reports", "fa-flag"),
		item("general.profile", "user/profile", "fa-user"),
		{
			Title: translator.Trans("general.developer"), Icon: "fa-code-branch",
			Active: strings.HasPrefix(current, "user/oauth"),
			Children: []view.MenuItem{
				item("general.oauth-manage", "user/oauth/manage", "fa-feather-alt"),
			},
		},
	}

	minimum, maximum := "0", "0"
	if parts := strings.Split(options.Get("sign_score"), ","); len(parts) == 2 {
		minimum, maximum = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	}
	returnScore := "no-return-score"
	if options.Bool("return_score", true) {
		returnScore = "will-return-score"
	}
	scoreIntro := translator.Trans("user.score-intro.introduction", map[string]string{
		"initial_score": options.Get("user_initial_score"),
		"score-from":    minimum,
		"score-to":      maximum,
		"return-score":  translator.Trans("user.score-intro." + returnScore),
	})
	rates := []view.Rate{
		{Title: translator.Trans("user.score-intro.rates.storage",
			map[string]string{"score": options.Get("score_per_storage")})},
		{Title: translator.Trans("user.score-intro.rates.player",
			map[string]string{"score": options.Get("score_per_player")})},
		{Title: translator.Trans("user.score-intro.rates.closet",
			map[string]string{"score": options.Get("score_per_closet_item")})},
	}

	announcement := template.HTML("")
	if row, err := repo.NewCommunicationRepository(ctx.Raw()).
		FindLatestAnnouncement(locale); err == nil && row != nil &&
		row.Status == repo.CommunicationPublished {
		announcement = template.HTML(renderCommunication(row.Source, row.Blocks))
	}

	extra, _ := json.Marshal(map[string]any{
		"unverified": options.Bool("require_verification", false) && !user.Verified,
	})

	data := view.UserData{
		BaseData:        buildBaseData(ctx, options, locale, siteName),
		Title:           translator.Trans("general.dashboard"),
		DarkMode:        user.DarkMode,
		NavbarColor:     navbarColor,
		ColorMode:       view.ColorMode(navbarColor),
		SidebarColor:    sidebarColor,
		Nickname:        user.Nickname,
		AvatarURL:       fmt.Sprintf("/avatar/%d?size=45", user.Avatar),
		AvatarPNGURL:    fmt.Sprintf("/avatar/%d?size=45&png=1", user.Avatar),
		IsAdmin:         user.IsAdmin(),
		MenuItems:       menu,
		ExploreItems:    append([]view.MenuItem{item("general.skinlib", "skinlib", "fa-archive")}, pluginMenuItems("explore")...),
		Languages:       languageOptions(ctx, locale),
		CurrentLanguage: i18n.Name(locale),
		Announcement:    announcement,
		ScoreIntro:      scoreIntro,
		Rates:           rates,
		ExtraJSON:       template.JS(extra),
	}
	if data.Nickname == "" {
		data.Nickname = user.Email
	}

	body, err := renderPage(ctx, translator, "user_index", data)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Data(nethttp.StatusOK, "text/html; charset=utf-8", body)
}

// userPageShell 构建用户中心最外层布局（header/sidebar/user-panel）。
func (r *UserController) userPageShell(ctx httpctx.Context, titleKey string) (*view.UserData,
	*i18n.Translator, *web.Response) {
	user, err := currentUser(ctx)
	if err != nil {
		return nil, nil, ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return nil, nil, ctx.Response().Redirect(nethttp.StatusFound, "/auth/login")
	}

	options := service.NewOption(ctx.Raw())
	locale := localeMiddleware.LocaleOf(ctx)
	translator := i18n.New(locale, repo.NewLanguageLineRepository(ctx.Raw()).Overrides(locale))
	siteName := localizedOption(options, "site_name", locale, "NeoSkin")

	navbarColor := options.Get("navbar_color")
	if navbarColor == "" {
		navbarColor = "cyan"
	}
	sidebarColor := options.Get("sidebar_color")
	if sidebarColor == "" {
		sidebarColor = "dark-maroon"
	}
	if user.DarkMode {
		sidebarColor = strings.ReplaceAll(sidebarColor, "light", "dark")
	}

	current := strings.Trim(ctx.Request().Path(), "/")
	item := func(key, link, icon string) view.MenuItem {
		return view.MenuItem{
			Title: translator.Trans(key), Link: "/" + link, Icon: icon,
			Active: current == link || strings.HasPrefix(current, link+"/"),
		}
	}
	data := view.UserData{
		BaseData:        buildBaseData(ctx, options, locale, siteName),
		Title:           translator.Trans(titleKey),
		DarkMode:        user.DarkMode,
		NavbarColor:     navbarColor,
		ColorMode:       view.ColorMode(navbarColor),
		SidebarColor:    sidebarColor,
		Nickname:        user.Nickname,
		Email:           user.Email,
		AvatarURL:       fmt.Sprintf("/avatar/%d?size=45", user.Avatar),
		AvatarPNGURL:    fmt.Sprintf("/avatar/%d?size=45&png=1", user.Avatar),
		IsAdmin:         user.IsAdmin(),
		Languages:       languageOptions(ctx, locale),
		CurrentLanguage: i18n.Name(locale),
		MenuItems: []view.MenuItem{
			item("general.dashboard", "user", "fa-tachometer-alt"),
			{Title: "站内信", Link: "/user/inbox", Icon: "fa-envelope",
				Active: strings.HasPrefix(current, "user/inbox")},
			item("general.my-closet", "user/closet", "fa-star"),
			item("general.player-manage", "user/player", "fa-users"),
			item("general.my-reports", "user/reports", "fa-flag"),
			item("general.profile", "user/profile", "fa-user"),
			{
				Title: translator.Trans("general.developer"), Icon: "fa-code-branch",
				Active: strings.HasPrefix(current, "user/oauth"),
				Children: []view.MenuItem{
					item("general.oauth-manage", "user/oauth/manage", "fa-feather-alt"),
				},
			},
		},
		ExploreItems: []view.MenuItem{item("general.skinlib", "skinlib", "fa-archive")},
		ExtraJSON:    "{}",
	}
	data.MenuItems = append(data.MenuItems, pluginMenuItems("user")...)
	badges := plugin.DefaultHook.UserBadges()
	plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventRenderingBadges, Payload: &badges})
	data.Badges = badges
	if data.Nickname == "" {
		data.Nickname = user.Email
	}
	return &data, translator, nil
}

func renderUserPage(ctx httpctx.Context, templateName string, data *view.UserData,
	translator *i18n.Translator) *web.Response {
	body, err := renderPage(ctx, translator, templateName, data)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Data(nethttp.StatusOK, "text/html; charset=utf-8", body)
}

// ProfilePage 处理 GET /user/profile。
func (r *UserController) ProfilePage(ctx httpctx.Context) *web.Response {
	data, translator, resp := r.userPageShell(ctx, "general.profile")
	if resp != nil {
		return resp
	}
	return renderUserPage(ctx, "user_profile", data, translator)
}

// PlayerPage 处理 GET /user/player。
func (r *UserController) PlayerPage(ctx httpctx.Context) *web.Response {
	data, translator, resp := r.userPageShell(ctx, "general.player-manage")
	if resp != nil {
		return resp
	}
	return renderUserPage(ctx, "user_player", data, translator)
}

// ClosetPage 处理 GET /user/closet。
func (r *UserController) ClosetPage(ctx httpctx.Context) *web.Response {
	data, translator, resp := r.userPageShell(ctx, "general.my-closet")
	if resp != nil {
		return resp
	}
	return renderUserPage(ctx, "user_closet", data, translator)
}

// OAuthPage 处理 GET /user/oauth/manage。
func (r *UserController) OAuthPage(ctx httpctx.Context) *web.Response {
	data, translator, resp := r.userPageShell(ctx, "general.oauth-manage")
	if resp != nil {
		return resp
	}
	return renderUserPage(ctx, "user_oauth", data, translator)
}

func reportStatusText(status int) string {
	switch status {
	case 1:
		return "处理完成"
	case 2:
		return "已被拒绝"
	default:
		return "正在处理"
	}
}

func pagination(base string, page, perPage, total int) view.Pagination {
	result := view.Pagination{Page: page, Total: total}
	if page > 1 {
		result.PrevURL = fmt.Sprintf("%s?page=%d", base, page-1)
	}
	if page*perPage < total {
		result.NextURL = fmt.Sprintf("%s?page=%d", base, page+1)
	}
	return result
}

// ReportsPage 处理 GET /user/reports。
func (r *UserController) ReportsPage(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Redirect(nethttp.StatusFound, "/auth/login")
	}
	page := ctx.Request().InputInt("page", 1)
	if page < 1 {
		page = 1
	}
	const perPage = 10
	reports := repo.NewReportRepository(ctx.Raw())
	total, _ := reports.CountByReporter(user.UID)
	rows, err := reports.PageByReporter(user.UID, perPage, (page-1)*perPage)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	data, translator, resp := r.userPageShell(ctx, "general.my-reports")
	if resp != nil {
		return resp
	}
	items := make([]view.ReportItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, view.ReportItem{
			TID: row.TID, Reason: row.Reason,
			StatusText: reportStatusText(row.Status), Time: row.ReportAt,
		})
	}
	data.Reports = items
	data.Pagination = pagination("/user/reports", page, perPage, total)
	return renderUserPage(ctx, "user_reports", data, translator)
}

// InboxPage 处理 GET /user/inbox。
func (r *UserController) InboxPage(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Redirect(nethttp.StatusFound, "/auth/login")
	}
	page := ctx.Request().InputInt("page", 1)
	if page < 1 {
		page = 1
	}
	const perPage = 10
	notifications := repo.NewNotificationRepository(ctx.Raw())
	total, _ := notifications.CountByUser(user.UID)
	rows, err := notifications.PageByUser(user.UID, perPage, (page-1)*perPage)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	data, translator, resp := r.userPageShell(ctx, "user/inbox")
	if resp != nil {
		return resp
	}
	items := make([]view.MessageItem, 0, len(rows))
	for _, row := range rows {
		title, _ := row.Data["title"].(string)
		status := "未读"
		if row.ReadAt != "" {
			status = "已读"
		}
		items = append(items, view.MessageItem{
			ID: row.ID, Title: title, StatusText: status,
			Time: row.CreatedAt, URL: "/user/inbox/" + row.ID,
		})
	}
	data.Messages = items
	data.Title = "站内信"
	data.Pagination = pagination("/user/inbox", page, perPage, total)
	return renderUserPage(ctx, "user_inbox", data, translator)
}

// MessagePage 处理 GET /user/inbox/{id}。
func (r *UserController) MessagePage(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Redirect(nethttp.StatusFound, "/auth/login")
	}
	id := ctx.Request().Route("id")
	notifications := repo.NewNotificationRepository(ctx.Raw())
	row, err := notifications.FindByUser(user.UID, id)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if row == nil {
		return ctx.Response().String(nethttp.StatusNotFound, "Not Found")
	}
	if row.ReadAt == "" {
		_ = notifications.MarkRead(user.UID, id)
	}

	data, translator, resp := r.userPageShell(ctx, "user/inbox")
	if resp != nil {
		return resp
	}
	title, _ := row.Data["title"].(string)
	content, _ := row.Data["content"].(string)
	data.Title = title
	data.MessageTitle = title
	data.MessageContent = template.HTML(content)
	data.MessageTime = row.CreatedAt
	return renderUserPage(ctx, "user_message", data, translator)
}

// ruleAndLength 返回角色名规则与长度提示（供玩家/衣柜页面 extra 使用）。
func ruleAndLength(ctx httpctx.Context) (string, string) {
	_, err := currentUser(ctx)
	if err != nil {
		return "", ""
	}
	options := service.NewOption(ctx.Raw())
	translator := i18n.New(localeMiddleware.LocaleOf(ctx), nil)
	rule := options.Get("player_name_rule")
	if rule == "" {
		rule = "official"
	}
	min := options.Int("player_name_length_min", 3)
	max := options.Int("player_name_length_max", 16)
	return translator.Trans("user.player.player-name-rule." + rule),
		translator.Trans("user.player.player-name-length",
			map[string]string{"min": fmt.Sprint(min), "max": fmt.Sprint(max)})
}

func playerPageExtra(ctx httpctx.Context) template.JS {
	user, err := currentUser(ctx)
	if err != nil || user == nil {
		return ""
	}
	rule, length := ruleAndLength(ctx)
	count, _ := repo.NewPlayerRepository(ctx.Raw()).CountByUID(user.UID)
	options := service.NewOption(ctx.Raw())
	encoded, _ := json.Marshal(map[string]any{
		"count": count, "rule": rule, "length": length,
		"unverified": options.Bool("require_verification", false) && !user.Verified,
	})
	return template.JS(encoded)
}

func closetPageExtra(ctx httpctx.Context) template.JS {
	user, err := currentUser(ctx)
	if err != nil || user == nil {
		return ""
	}
	rule, length := ruleAndLength(ctx)
	options := service.NewOption(ctx.Raw())
	encoded, _ := json.Marshal(map[string]any{
		"unverified": options.Bool("require_verification", false) && !user.Verified,
		"rule":       rule,
		"length":     length,
	})
	return template.JS(encoded)
}
