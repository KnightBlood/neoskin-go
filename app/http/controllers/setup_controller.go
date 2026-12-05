package controllers

import (
	"context"
	"fmt"
	laravelhash "go.laravel.com/hash"
	"go.laravel.com/validation/rule"
	"net"
	nethttp "net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	httpctx "neoskin/app/http/httpctx"

	laraveldb "go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/web"

	"neoskin/app/facades"
	localeMiddleware "neoskin/app/http/middleware"
	"neoskin/database/migrations"
	"neoskin/db/sqlsrv"
	"neoskin/internal/i18n"
	"neoskin/internal/model"
	"neoskin/internal/oauth"
	"neoskin/internal/repo"
	"neoskin/internal/runtime"
	"neoskin/internal/service"
	"neoskin/internal/view"
)

// 安装向导试连数据库时使用的框架驱动。
var (
	sqliteDriver   = sqlite.Driver
	mysqlDriver    = mysql.Driver
	postgresDriver = postgres.Driver
	sqlsrvDriver   = sqlsrv.Driver
)

// SetupController 对应源 SetupController（安装向导）。
type SetupController struct{}

func NewSetupController() *SetupController {
	return &SetupController{}
}

// lockPath 对应 PHP storage_path('install.lock')。
func lockPath() string {
	return filepath.Join(runtime.StorageRoot(), "install.lock")
}

func installed() bool {
	_, err := os.Stat(lockPath())
	return err == nil
}

// Show 处理 GET /setup。
func (r *SetupController) Show(ctx httpctx.Context) *web.Response {
	if installed() {
		return lockedResponse(ctx)
	}
	return renderSetupPage(ctx, "setup_welcome", "setup.wizard.welcome.title", nil)
}

func lockedResponse(ctx httpctx.Context) *web.Response {
	// PHP `CheckInstallation`：已安装时渲染 setup.locked 视图（不是 JSON）。
	return renderSetupPage(ctx, "setup_locked", "setup.locked.title", nil)
}

// Database 处理 ANY /setup/database。
func (r *SetupController) Database(ctx httpctx.Context) *web.Response {
	if installed() {
		return lockedResponse(ctx)
	}

	if ctx.Request().Method() == nethttp.MethodGet {
		values := envFileValues(".env")
		if _, err := openSetupConnection(values); err == nil {
			return ctx.Response().Redirect(nethttp.StatusFound, "/setup/info")
		}
		return renderSetupPage(ctx, "setup_database", "setup.wizard.database.title", values)
	}

	input := func(key string) string { return strings.TrimSpace(ctx.Request().Input(key)) }
	values := map[string]string{
		"DB_CONNECTION": input("type"),
		"DB_HOST":       input("host"),
		"DB_PORT":       input("port"),
		"DB_DATABASE":   input("db"),
		"DB_USERNAME":   input("username"),
		"DB_PASSWORD":   input("password"),
		"DB_PREFIX":     input("prefix"),
	}
	conn, err := openSetupConnection(values)
	if err != nil {
		return ctx.Response().Json(nethttp.StatusInternalServerError, httpctx.Json{
			"message": err.Error(),
		})
	}
	_ = conn.Close()

	if err := updateEnvFile(".env", values); err != nil {
		return ctx.Response().Json(nethttp.StatusInternalServerError, httpctx.Json{
			"message": err.Error(),
		})
	}
	return ctx.Response().Redirect(nethttp.StatusFound, "/setup/info")
}

// Info 处理 GET /setup/info。
func (r *SetupController) Info(ctx httpctx.Context) *web.Response {
	if installed() {
		return lockedResponse(ctx)
	}
	return renderSetupPage(ctx, "setup_info", "setup.wizard.info.title", nil)
}

// Finish 处理 POST /setup/finish。
func (r *SetupController) Finish(ctx httpctx.Context) *web.Response {
	if installed() {
		return lockedResponse(ctx)
	}

	// PHP：
	//   'email' => required|email，'nickname' => required，
	//   'password' => required|min:8|max:32|confirmed，'site_name' => required。
	vr := vRules(ctx)
	form := struct {
		Email                string `json:"email"`
		Nickname             string `json:"nickname"`
		Password             string `json:"password"`
		PasswordConfirmation string `json:"password_confirmation"`
		SiteName             string `json:"site_name"`
	}{
		Email:                strings.TrimSpace(ctx.Request().Input("email")),
		Nickname:             strings.TrimSpace(ctx.Request().Input("nickname")),
		Password:             ctx.Request().Input("password"),
		PasswordConfirmation: ctx.Request().Input("password_confirmation"),
		SiteName:             strings.TrimSpace(ctx.Request().Input("site_name")),
	}
	errs, err := vForm(ctx, &form,
		rule.Field(&form.Email, vr.Required("email"), vr.Email("email")),
		rule.Field(&form.Nickname, vr.Required("nickname")),
		rule.Field(&form.Password,
			vr.Required("password"),
			vr.MinString("password", 8),
			vr.MaxString("password", 32),
			vr.Confirmed("password")),
		rule.Field(&form.SiteName, vr.Required("site_name")),
	)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	if len(errs) > 0 {
		return vFailed(ctx, errs)
	}
	email := form.Email
	nickname := form.Nickname
	password := form.Password
	siteName := form.SiteName

	conn, err := openSetupConnection(envFileValues(".env"))
	if err != nil {
		return ctx.Response().Json(nethttp.StatusInternalServerError, httpctx.Json{
			"message": err.Error(),
		})
	}
	defer conn.Close()
	setupCtx := conn.Context(context.Background())

	if _, err := oauth.RuntimeKeys(); err != nil {
		return ctx.Response().Json(nethttp.StatusInternalServerError, httpctx.Json{
			"message": err.Error(),
		})
	}
	if _, err := (laraveldb.Migrator{DB: conn, Migrations: migrations.All}).Migrate(setupCtx); err != nil {
		return ctx.Response().Json(nethttp.StatusInternalServerError, httpctx.Json{
			"message": err.Error(),
		})
	}

	options := service.NewOption(setupCtx)
	_ = options.Set("site_name", siteName)
	_ = options.Set("site_url", "http://"+ctx.Request().Host())
	_ = options.Set("version", facades.Config().GetString("app.version", "6.0.11_patch"))

	hashed, err := laravelhash.Make(ctx.Raw(), password)
	if err != nil {
		return ctx.Response().Json(nethttp.StatusInternalServerError, httpctx.Json{
			"message": err.Error(),
		})
	}
	initialScore := options.Int("user_initial_score", 1000)
	users := repo.NewUserRepository(setupCtx)
	uid, err := users.Insert(email, nickname, hashed, ctx.Request().Ip(), initialScore)
	if err != nil {
		return ctx.Response().Json(nethttp.StatusInternalServerError, httpctx.Json{
			"message": err.Error(),
		})
	}
	yesterday := time.Now().Add(-24 * time.Hour)
	_, err = laraveldb.Table("users").WhereEq("uid", uid).Update(setupCtx, laraveldb.Values{
		"permission":   model.PermissionSuper,
		"verified":     true,
		"last_sign_at": yesterday.UTC().Truncate(time.Second),
	})
	if err != nil {
		return ctx.Response().Json(nethttp.StatusInternalServerError, httpctx.Json{
			"message": err.Error(),
		})
	}

	if err := os.MkdirAll(filepath.Dir(lockPath()), 0o755); err != nil {
		return ctx.Response().Json(nethttp.StatusInternalServerError, httpctx.Json{
			"message": err.Error(),
		})
	}
	if err := os.WriteFile(lockPath(), []byte{}, 0o644); err != nil {
		return ctx.Response().Json(nethttp.StatusInternalServerError, httpctx.Json{
			"message": err.Error(),
		})
	}

	return renderSetupPage(ctx, "setup_finish", "setup.wizard.finish.title", nil)
}

// openSetupConnection 用安装向导填写的参数试连数据库。
//
// 安装阶段 .env 还没写好，应用启动时建立的连接可能不可用，因此这里直接用
// 框架的 db.Open 打开一个独立连接（与启动后使用的是同一套驱动与方言）。
func openSetupConnection(values map[string]string) (*laraveldb.DB, error) {
	conn, err := laraveldb.Open(laraveldb.Config{
		URL:      setupDatabaseURL(values),
		BasePath: ".",
	}, sqliteDriver, mysqlDriver, postgresDriver, sqlsrvDriver)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := laraveldb.SelectOne[int](conn.Context(ctx), "select 1"); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return conn, nil
}

// setupDatabaseURL 把安装表单的 DB_* 字段拼成框架使用的 DATABASE_URL。
func setupDatabaseURL(values map[string]string) string {
	value := func(key, fallback string) string {
		if trimmed := strings.TrimSpace(values[key]); trimmed != "" {
			return trimmed
		}

		return fallback
	}

	connection := strings.ToLower(value("DB_CONNECTION", "mysql"))
	host := value("DB_HOST", "127.0.0.1")
	port := strings.TrimSpace(values["DB_PORT"])
	database := value("DB_DATABASE", "blessing_skin")
	username := strings.TrimSpace(values["DB_USERNAME"])
	password := values["DB_PASSWORD"]

	switch connection {
	case "sqlite", "sqlite3":
		return "sqlite:" + database
	case "pgsql", "postgres", "postgresql":
		return setupURL("postgres", username, password, host, port, "5432", database)
	case "mariadb":
		return setupURL("mariadb", username, password, host, port, "3306", database)
	case "sqlsrv", "sqlserver", "mssql":
		return setupURL("sqlsrv", username, password, host, port, "1433", database)
	}

	return setupURL("mysql", username, password, host, port, "3306", database)
}

func setupURL(scheme, username, password, host, port, defaultPort, database string) string {
	if port == "" {
		port = defaultPort
	}

	u := &url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(host, port),
	}
	if database != "" {
		u.Path = "/" + database
	}
	if username != "" {
		u.User = url.UserPassword(username, password)
	}

	return u.String()
}

var envLinePattern = regexp.MustCompile(`^([A-Z0-9_]+)=`)

func envFileValues(path string) map[string]string {
	values := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return values
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		match := envLinePattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		values[match[1]] = strings.TrimSpace(strings.TrimPrefix(line, match[1]+"="))
	}
	return values
}

func updateEnvFile(path string, values map[string]string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		data = []byte{}
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	seen := map[string]bool{}
	for i, line := range lines {
		match := envLinePattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		key := match[1]
		value, ok := values[key]
		if !ok {
			continue
		}
		lines[i] = fmt.Sprintf("%s=%s", key, value)
		seen[key] = true
	}
	for key, value := range values {
		if seen[key] {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s=%s", key, value))
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}

func csrfToken(ctx httpctx.Context) string {
	if session := ctx.Request().Session(); session != nil {
		return session.Token()
	}
	return ""
}

// renderSetupPage 渲染安装向导页面。
func renderSetupPage(ctx httpctx.Context, page, titleKey string,
	values map[string]string) *web.Response {
	locale := localeMiddleware.LocaleOf(ctx)
	translator := i18n.New(locale, nil)
	data := view.SetupData{
		Locale:     locale,
		Title:      translator.Trans(titleKey),
		CSRF:       csrfToken(ctx),
		Version:    facades.Config().GetString("app.version", "6.0.11_patch"),
		Values:     values,
		StyleCSS:   view.AssetURL("", view.Asset("style.", ".css", "style.1dd8a8a.css")),
		SpectreCSS: view.AssetURL("", view.Asset("spectre.", ".css", "spectre.e885dd0.css")),
	}
	body, err := renderPage(ctx, translator, page, data)
	if err != nil {
		return ctx.Response().String(nethttp.StatusInternalServerError, err.Error())
	}
	return ctx.Response().Data(nethttp.StatusOK, "text/html; charset=utf-8", body)
}
