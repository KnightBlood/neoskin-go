package middleware

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/web"

	"neoskin/internal/runtime"
	"neoskin/internal/update"
)

// RedirectToSetup 对应 PHP `App\Http\Middleware\RedirectToSetup`。
//
//   - 没有 install.lock：除 setup* 之外一律 302 /setup；
//   - 已安装且 option('version') 落后：请求期执行一次 `update`
//     （迁移 + 版本号 + install.lock + 清缓存）。
type RedirectToSetup struct{}

// NewRedirectToSetup 返回全局中间件实例。
func NewRedirectToSetup() RedirectToSetup { return RedirectToSetup{} }

// Handle 执行安装/升级判断。
func (m RedirectToSetup) Handle(r *web.Request, next web.Next) *web.Response {
	path := strings.TrimPrefix(r.URL.Path, "/")

	if isSetupPath(path) || strings.HasPrefix(path, "__neoskin/") {
		return next(r)
	}

	if installed() {
		if err := update.EnsureUpgraded(r.Context()); err != nil {
			fmt.Fprintln(os.Stderr, "auto update skipped:", err)
		}

		return next(r)
	}

	host := r.Host
	if host == "" {
		host = "localhost"
	}

	return web.Redirect("http://" + host + "/setup").WithStatus(http.StatusFound)
}

// isSetupPath 等价于 `$request->is('setup*')`：按路径段匹配，setupx 不算。
func isSetupPath(path string) bool {
	path = strings.TrimPrefix(path, "/")

	return path == "setup" || strings.HasPrefix(path, "setup/")
}

func installed() bool {
	_, err := os.Stat(filepath.Join(runtime.StorageRoot(), "install.lock"))

	return err == nil
}
