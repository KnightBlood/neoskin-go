package controllers

import (
	"fmt"
	laravelhash "go.laravel.com/hash"
	nethttp "net/http"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/web"

	"neoskin/internal/auth"
	"neoskin/internal/captcha"
	"neoskin/internal/model"
	"neoskin/internal/plugin"
	"neoskin/internal/repo"
	"neoskin/internal/service"
)

type AuthController struct{}

func NewAuthController() *AuthController {
	return &AuthController{}
}

// LoginPage 渲染登录页（auth.login）。
func (r *AuthController) LoginPage(ctx httpctx.Context) *web.Response {
	if user, err := currentUser(ctx); err == nil && user != nil {
		return ctx.Response().Redirect(nethttp.StatusFound, "/user")
	}
	options := pageOptions(ctx)
	tooManyFails := captcha.LoginFailCount(ctx.Raw(), ctx.Request().Ip()) > captchaRequiredFails
	return renderAuthPage(ctx, "auth_login", "auth.login.title", map[string]any{
		"tooManyFails": tooManyFails,
		"recaptcha":    options.Get("recaptcha_sitekey"),
		"invisible":    options.Bool("recaptcha_invisible", false),
	}, pullFlash(ctx, "msg"), "", "")
}

// Login 处理 POST /auth/login（JSON / form / query）。
func (r *AuthController) Login(ctx httpctx.Context) *web.Response {
	vr := vRules(ctx)
	form := struct {
		Identification string `json:"identification"`
		Password       string `json:"password"`
	}{
		Identification: strings.TrimSpace(ctx.Request().Input("identification")),
		Password:       ctx.Request().Input("password"),
	}
	// PHP：'identification' => required，'password' => required|min:6|max:32。
	errs, err := vForm(ctx, &form,
		rule.Field(&form.Identification, vr.Required("identification")),
		rule.Field(&form.Password,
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

	identification := form.Identification
	password := form.Password

	users := repo.NewUserRepository(ctx.Raw())
	players := repo.NewPlayerRepository(ctx.Raw())

	var findErr error

	// PHP：同一 IP 登录失败超过 3 次后要求验证码（本地验证码或 reCAPTCHA）。
	loginFails := captcha.LoginFailCount(ctx.Raw(), ctx.Request().Ip())
	if loginFails > captchaRequiredFails {
		options := service.NewOption(ctx.Raw())
		captchaForm := struct {
			Captcha string `json:"captcha"`
		}{Captcha: strings.TrimSpace(ctx.Request().Input("captcha"))}
		captchaErrs, captchaErr := vForm(ctx, &captchaForm,
			rule.Field(&captchaForm.Captcha,
				vr.Required("captcha"),
				vr.Captcha(options, captchaForm.Captcha)),
		)
		if captchaErr != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, captchaErr.Error())
		}
		if len(captchaErrs) > 0 {
			return vFailed(ctx, captchaErrs)
		}
	}

	var user *model.User
	if strings.Contains(identification, "@") {
		user, findErr = users.FindByEmail(identification)
	} else {
		player, detailErr := players.FindDetailByName(identification)
		findErr = detailErr
		if player != nil {
			if player.Permission == model.PermissionBanned {
				return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
					"code": 1, "message": t(ctx, "auth.check.banned"),
					"data": httpctx.Json{"login_fails": loginFails},
				})
			}
			user, findErr = users.FindByID(player.UID)
		}
	}
	if findErr != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, findErr.Error())
	}

	if user == nil {
		// PHP：账号不存在返回 code 2 + auth.validation.user，且不计入失败次数。
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 2, "message": t(ctx, "auth.validation.user"),
		})
	}
	if !laravelhash.Check(password, user.Password) {
		fails := captcha.LoginFailIncrement(ctx.Raw(), ctx.Request().Ip())
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "auth.validation.password"),
			"data": httpctx.Json{"login_fails": fails},
		})
	}
	if user.Permission == model.PermissionBanned {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "auth.check.banned"),
		})
	}

	cookies, err := auth.Login(ctx.Raw(), users, user.UID, truthy(ctx.Request().Input("keep")))
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	// PHP：登录成功后清空失败计数（Session::forget + Cache::forget）。
	captcha.LoginFailReset(ctx.Raw(), ctx.Request().Ip())
	plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventUserLoggedIn, Payload: user.UID})
	plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventUserAuthenticated, Payload: user.UID})

	return auth.AttachCookies(ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "auth.login.success"),
		"data": httpctx.Json{"uid": user.UID, "redirectTo": "/user"},
	}), cookies)
}

// Logout 处理 POST /auth/logout。
func (r *AuthController) Logout(ctx httpctx.Context) *web.Response {
	users := repo.NewUserRepository(ctx.Raw())
	cookies, err := auth.Logout(ctx.Raw(), users)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	return auth.AttachCookies(ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "auth.logout.success"),
	}), cookies)
}

type userJSON struct {
	UID          int    `json:"uid"`
	Email        string `json:"email"`
	Nickname     string `json:"nickname"`
	Locale       string `json:"locale"`
	Score        int    `json:"score"`
	Avatar       int    `json:"avatar"`
	IP           string `json:"ip"`
	DarkMode     bool   `json:"is_dark_mode"`
	Permission   int    `json:"permission"`
	LastSignAt   string `json:"last_sign_at"`
	RegisterAt   string `json:"register_at"`
	Verified     bool   `json:"verified"`
	Verification string `json:"verification_token"`
}

// User 处理 GET /api/user。
func (r *AuthController) User(ctx httpctx.Context) *web.Response {
	users := repo.NewUserRepository(ctx.Raw())
	user, req, err := auth.CurrentUser(ctx.Raw(), users)
	ctx.Request().SetRaw(req)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}

	return ctx.Response().Json(nethttp.StatusOK, userToJSON(user))
}

// Captcha 生成验证码图片并写入 session（PHP 源为 JPEG）。
func (r *AuthController) Captcha(ctx httpctx.Context) *web.Response {
	phrase, image, err := captcha.Generate()
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	if session := ctx.Request().Session(); session != nil {
		session.Put("captcha", phrase)
	}

	return ctx.Response().Data(nethttp.StatusOK, "image/jpeg", image)
}

// RegisterPage 最小注册页（CSRF meta + 验证码）。
// RegisterPage 渲染注册页（auth.register）。
func (r *AuthController) RegisterPage(ctx httpctx.Context) *web.Response {
	if user, err := currentUser(ctx); err == nil && user != nil {
		return ctx.Response().Redirect(nethttp.StatusFound, "/user")
	}
	options := pageOptions(ctx)
	return renderAuthPage(ctx, "auth_register", "auth.register.title", map[string]any{
		"player":    options.Bool("register_with_player_name", true),
		"recaptcha": options.Get("recaptcha_sitekey"),
		"invisible": options.Bool("recaptcha_invisible", false),
	}, pullFlash(ctx, "msg"), "", "")
}

// Register 处理 POST /auth/register。
func (r *AuthController) Register(ctx httpctx.Context) *web.Response {
	options := service.NewOption(ctx.Raw())
	users := repo.NewUserRepository(ctx.Raw())
	players := repo.NewPlayerRepository(ctx.Raw())

	withPlayer := options.Bool("register_with_player_name", true)

	vr := vRules(ctx)
	form := struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		Captcha    string `json:"captcha"`
		PlayerName string `json:"player_name"`
		Nickname   string `json:"nickname"`
	}{
		Email:      strings.TrimSpace(ctx.Request().Input("email")),
		Password:   ctx.Request().Input("password"),
		Captcha:    strings.TrimSpace(ctx.Request().Input("captcha")),
		PlayerName: strings.TrimSpace(ctx.Request().Input("player_name")),
		Nickname:   strings.TrimSpace(ctx.Request().Input("nickname")),
	}

	// PHP：'email' => required|email|unique:users，
	// 'password' => required|min:8|max:32，'captcha' => [required, Captcha]，
	// 再按 register_with_player_name 追加 player_name 或 nickname。字段声明顺序
	// 与 PHP 的规则数组一致，因此首条错误也一致。
	fields := []validation.FieldRules{
		rule.Field(&form.Email,
			vr.Required("email"),
			vr.Email("email"),
			vr.Unique("email", "users", "email")),
		rule.Field(&form.Password,
			vr.Required("password"),
			vr.MinString("password", 8),
			vr.MaxString("password", 32)),
		rule.Field(&form.Captcha,
			vr.Required("captcha"),
			vr.Captcha(options, form.Captcha)),
	}
	if withPlayer {
		minLength := options.Int("player_name_length_min", 3)
		maxLength := options.Int("player_name_length_max", 16)
		fields = append(fields, rule.Field(&form.PlayerName,
			vr.Required("player_name"),
			vr.PlayerName(options, form.PlayerName),
			vr.MinString("player_name", minLength),
			vr.MaxString("player_name", maxLength)))
	} else {
		fields = append(fields, rule.Field(&form.Nickname,
			vr.Required("nickname"),
			vr.MaxString("nickname", 255)))
	}

	errs, err := vForm(ctx, &form, fields...)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}

	email := form.Email
	password := form.Password
	playerName := form.PlayerName
	nickname := form.Nickname

	if withPlayer {
		if existing, _ := players.FindDetailByName(playerName); existing != nil {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 1, "message": t(ctx, "user.player.add.repeated"),
			})
		}
	}

	regsPerIP := options.Int("regs_per_ip", 3)
	if count, _ := users.CountByIP(ctx.Request().Ip()); count >= regsPerIP {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "auth.register.max", "regs", fmt.Sprint(regsPerIP)),
		})
	}

	hashed, err := laravelhash.Make(ctx.Raw(), password)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	displayName := nickname
	if withPlayer {
		displayName = playerName
	}
	uid, err := users.Insert(email, displayName, hashed, ctx.Request().Ip(),
		options.Int("user_initial_score", 1000))
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}

	if withPlayer {
		if _, err := players.InsertWithSkin(uid, playerName, 0); err != nil {
			return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
		}
	}

	cookies, err := auth.Login(ctx.Raw(), users, uid, false)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventUserRegistered, Payload: uid})
	plugin.DefaultDispatcher.Dispatch(plugin.Event{Name: plugin.EventUserLoggedIn, Payload: uid})

	return auth.AttachCookies(ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "auth.register.success"),
		"data": httpctx.Json{"uid": uid},
	}), cookies)
}
