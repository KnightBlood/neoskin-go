package controllers

import (
	"crypto/sha1"
	"fmt"
	"go.laravel.com/cache"
	laravelhash "go.laravel.com/hash"
	"go.laravel.com/validation/rule"
	nethttp "net/http"
	"strings"
	"time"

	httpctx "neoskin/app/http/httpctx"

	"go.laravel.com/web"

	"neoskin/internal/laravel"
	"neoskin/internal/repo"
	"neoskin/internal/service"
)

// Forgot 处理 GET /auth/forgot。
func (r *AuthController) Forgot(ctx httpctx.Context) *web.Response {
	if user, err := currentUser(ctx); err == nil && user != nil {
		return ctx.Response().Redirect(nethttp.StatusFound, "/user")
	}
	options := pageOptions(ctx)
	return renderAuthPage(ctx, "auth_forgot", "auth.forgot.title", map[string]any{
		"recaptcha": options.Get("recaptcha_sitekey"),
		"invisible": options.Bool("recaptcha_invisible", false),
	}, pullFlash(ctx, "msg"), "", "")
}

// HandleForgot 处理 POST /auth/forgot。
func (r *AuthController) HandleForgot(ctx httpctx.Context) *web.Response {
	_, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	options := service.NewOption(ctx.Raw())

	vr := vRules(ctx)
	form := struct {
		Email   string `json:"email"`
		Captcha string `json:"captcha"`
	}{
		Email:   strings.TrimSpace(ctx.Request().Input("email")),
		Captcha: strings.TrimSpace(ctx.Request().Input("captcha")),
	}
	// PHP：'email' => required|email，'captcha' => [required, Captcha]。
	errs, err := vForm(ctx, &form,
		rule.Field(&form.Email, vr.Required("email"), vr.Email("email")),
		rule.Field(&form.Captcha, vr.Required("captcha"), vr.Captcha(options, form.Captcha)),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	email := form.Email

	ip := ctx.Request().Ip()
	cacheKey := fmt.Sprintf("%x", sha1.Sum([]byte("last_mail_"+ip)))
	if last, ok, _ := cache.Get[int](ctx.Raw(), cacheKey); ok && last > 0 {
		if remain := 180 + last - int(time.Now().Unix()); remain > 0 {
			return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
				"code": 2, "message": t(ctx, "auth.forgot.frequent-mail"),
			})
		}
	}

	user, err := repo.NewUserRepository(ctx.Raw()).FindByEmail(email)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "auth.forgot.unregistered"),
		})
	}

	expires := time.Now().Add(time.Hour)
	signed, err := laravel.SignedPath("/auth/reset/"+fmt.Sprint(user.UID),
		map[string]string{"uid": fmt.Sprint(user.UID)}, &expires)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	url := "http://" + ctx.Request().Host() + signed
	siteName := service.NewOption(ctx.Raw()).Get("site_name")

	body := "<p>您收到这封邮件，是因为有人在 " + siteName + " 的密码重置功能中使用了您的地址。</p>" +
		`<p>点击此链接重置您的密码：<a href="` + url + `">` + url + `</a></p>` +
		"<p>如果您并没有访问过我们的网站，或没有进行上述操作，请忽略这封邮件。</p>"
	if err := sendMail(ctx.Raw(), email, "重置您在 "+siteName+" 上的账户密码", body); err != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 2, "message": t(ctx, "auth.forgot.failed", "msg", err.Error()),
		})
	}
	_ = cache.Put(ctx.Raw(), cacheKey, time.Now().Unix(), time.Hour)
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "auth.forgot.success"),
	})
}

// Reset 处理 GET /auth/reset/{uid}。
func (r *AuthController) Reset(ctx httpctx.Context) *web.Response {
	if !validSignedRequest(ctx) {
		return ctx.Response().Json(nethttp.StatusForbidden, httpctx.Json{
			"message": t(ctx, "auth.reset.invalid"),
		})
	}
	_, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	user, err := repo.NewUserRepository(ctx.Raw()).FindByID(ctx.Request().RouteInt("uid"))
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().String(nethttp.StatusNotFound, "Not Found")
	}
	return renderAuthPage(ctx, "auth_reset", "auth.reset.title", map[string]any{},
		"", "", user.Nickname)
}

// HandleReset 处理 POST /auth/reset/{uid}。
func (r *AuthController) HandleReset(ctx httpctx.Context) *web.Response {
	if !validSignedRequest(ctx) {
		return ctx.Response().Json(nethttp.StatusForbidden, httpctx.Json{
			"message": t(ctx, "auth.reset.invalid"),
		})
	}
	vr := vRules(ctx)
	passwordForm := struct {
		Password string `json:"password"`
	}{Password: ctx.Request().Input("password")}
	// PHP：'password' => required|min:8|max:32。
	errs, err := vForm(ctx, &passwordForm,
		rule.Field(&passwordForm.Password,
			vr.Required("password"),
			vr.MinString("password", 8),
			vr.MaxString("password", 32)),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	password := passwordForm.Password

	_, err = currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	users := repo.NewUserRepository(ctx.Raw())
	user, err := users.FindByID(ctx.Request().RouteInt("uid"))
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().String(nethttp.StatusNotFound, "Not Found")
	}
	hashed, err := laravelhash.Make(ctx.Raw(), password)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if err := users.UpdatePassword(user.UID, hashed); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "auth.reset.success"),
	})
}

// Verify 处理 GET /auth/verify/{user}。
func (r *AuthController) Verify(ctx httpctx.Context) *web.Response {
	_, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if !service.NewOption(ctx.Raw()).Bool("require_verification", false) {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "user.verification.disabled"),
		})
	}
	if !validSignedRequest(ctx) {
		return ctx.Response().Json(nethttp.StatusForbidden, httpctx.Json{
			"message": t(ctx, "auth.verify.invalid"),
		})
	}
	return renderAuthPage(ctx, "auth_verify", "auth.verify.title", map[string]any{},
		"", pullFlash(ctx, "errorMessage"), "")
}

// HandleVerify 处理 POST /auth/verify/{user}。
func (r *AuthController) HandleVerify(ctx httpctx.Context) *web.Response {
	if !validSignedRequest(ctx) {
		return ctx.Response().Json(nethttp.StatusForbidden, httpctx.Json{
			"message": t(ctx, "auth.verify.invalid"),
		})
	}
	vr := vRules(ctx)
	form := struct {
		Email string `json:"email"`
	}{Email: strings.TrimSpace(ctx.Request().Input("email"))}
	// PHP：'email' => required|email。
	errs, err := vForm(ctx, &form,
		rule.Field(&form.Email, vr.Required("email"), vr.Email("email")),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	email := form.Email

	_, err = currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	users := repo.NewUserRepository(ctx.Raw())
	user, err := users.FindByID(ctx.Request().RouteInt("user"))
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().String(nethttp.StatusNotFound, "Not Found")
	}
	if !strings.EqualFold(user.Email, email) {
		return ctx.Response().Json(nethttp.StatusUnprocessableEntity, httpctx.Json{
			"message": t(ctx, "auth.verify.not-matched"),
			"errors": httpctx.Json{
				"email": []string{"邮箱不匹配"},
			},
		})
	}
	if err := users.UpdateVerified(user.UID, true); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Redirect(nethttp.StatusFound, "/user")
}

// BindPage 处理 GET /auth/bind。
func (r *AuthController) BindPage(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}
	if user.Email != "" {
		return ctx.Response().Redirect(nethttp.StatusFound, "/user")
	}
	return renderAuthPage(ctx, "auth_bind", "auth.bind.title", map[string]any{},
		"", pullFlash(ctx, "errorMessage"), "")
}

// Bind 处理 POST /auth/bind（AuthController@fillEmail）。
func (r *AuthController) Bind(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}
	if user.Email != "" {
		return ctx.Response().Redirect(nethttp.StatusFound, "/user")
	}
	vr := vRules(ctx)
	form := struct {
		Email string `json:"email"`
	}{Email: strings.TrimSpace(ctx.Request().Input("email"))}
	// PHP：'email' => required|email|unique:users。
	errs, err := vForm(ctx, &form,
		rule.Field(&form.Email,
			vr.Required("email"),
			vr.Email("email"),
			vr.Unique("email", "users", "email")),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	email := form.Email

	users := repo.NewUserRepository(ctx.Raw())
	if err := users.UpdateEmail(user.UID, email); err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Redirect(nethttp.StatusFound, "/user")
}

// SendVerification 处理 POST /user/email-verification。
func (r *AuthController) SendVerification(ctx httpctx.Context) *web.Response {
	user, err := currentUser(ctx)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return ctx.Response().Json(nethttp.StatusUnauthorized, httpctx.Json{
			"message": "Unauthenticated.",
		})
	}
	options := service.NewOption(ctx.Raw())
	if !options.Bool("require_verification", false) {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "user.verification.disabled"),
		})
	}
	session := ctx.Request().Session()
	last := 0
	if session != nil {
		if value := session.Get("last_mail_time"); value != nil {
			_, _ = fmt.Sscan(fmt.Sprint(value), &last)
		}
	}
	if remain := 60 + last - int(time.Now().Unix()); remain > 0 {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "user.verification.frequent-mail"),
		})
	}
	if user.Verified {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 1, "message": t(ctx, "user.verification.verified"),
		})
	}

	signed, err := laravel.SignedPath("/auth/verify/"+fmt.Sprint(user.UID),
		map[string]string{"user": fmt.Sprint(user.UID)}, nil)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	url := "http://" + ctx.Request().Host() + signed
	siteName := options.Get("site_name")
	body := "<p>请点击下面的链接验证您的邮箱地址：</p>" +
		`<p><a href="` + url + `">` + url + `</a></p>` +
		"<p>如果您并没有注册 " + siteName + "，请忽略这封邮件。</p>"
	if err := sendMail(ctx.Raw(), user.Email, "验证您在 "+siteName+" 上的邮箱", body); err != nil {
		return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
			"code": 2, "message": t(ctx, "user.verification.failed", "msg", err.Error()),
		})
	}
	if session != nil {
		session.Put("last_mail_time", int(time.Now().Unix()))
	}
	return ctx.Response().Json(nethttp.StatusOK, httpctx.Json{
		"code": 0, "message": t(ctx, "user.verification.success"),
	})
}

// validSignedRequest 校验 Laravel 相对签名 URL（hasValidSignature(false)）。
func validSignedRequest(ctx httpctx.Context) bool {
	path := "/" + strings.TrimPrefix(ctx.Request().Path(), "/")
	raw := ""
	if origin := ctx.Request().Origin(); origin != nil && origin.URL != nil {
		raw = origin.URL.RawQuery
	}
	return laravel.ValidSignature(path, raw, time.Now())
}

// consumeCaptcha 校验并消费 session 中的验证码。
func consumeCaptcha(ctx httpctx.Context, input string) bool {
	expected := ""
	if session := ctx.Request().Session(); session != nil {
		if value := session.Pull("captcha"); value != nil {
			expected = fmt.Sprint(value)
		}
	}
	return expected != "" && strings.EqualFold(expected, input)
}
