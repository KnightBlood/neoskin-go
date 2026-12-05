package browser

import (
	"context"

	laraveldb "go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	laravelhash "go.laravel.com/hash"

	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"neoskin/internal/model"
	"neoskin/internal/repo"
	"neoskin/internal/service"
	"neoskin/internal/update"
	"neoskin/tests/support"
)

// TestBrowserFlows 启动真实服务后运行 Playwright 流程脚本，断言核心页面可用
// 且没有 console error。需要 public/app 前端产物与 tests/browser/node_modules。
// 默认跳过；设置 NEOSKIN_BROWSER_E2E=1 启用（CI 中启用）。
func TestBrowserFlows(t *testing.T) {
	if os.Getenv("NEOSKIN_BROWSER_E2E") != "1" {
		t.Skip("set NEOSKIN_BROWSER_E2E=1 to run browser E2E")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if !hasFrontendAssets(filepath.Join(root, "public", "app")) {
		t.Skip("public/app assets missing; run scripts/copy-frontend.ps1 first")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	if _, err := os.Stat(filepath.Join("node_modules", "playwright-core")); err != nil {
		t.Skip("run `npm install` in tests/browser first")
	}

	server := support.Start(t)
	seedBrowserUser(t, server.DBPath, filepath.Join(server.WorkDir, "storage"))

	command := exec.Command("node", filepath.Join("tests", "browser", "flows.mjs"))
	command.Dir = server.Root
	command.Env = append(os.Environ(), "NEOSKIN_BASE_URL="+server.BaseURL)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("playwright flows: %v\n%s", err, output)
	} else {
		t.Logf("playwright flows:\n%s", output)
	}
}

func hasFrontendAssets(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasSuffix(name, ".js") && !strings.HasSuffix(name, ".map") {
			return true
		}
	}
	return false
}

func seedBrowserUser(t *testing.T, dbPath, storage string) {
	t.Helper()
	conn, err := laraveldb.Open(laraveldb.Config{URL: "sqlite:" + dbPath, BasePath: "."}, sqlite.Driver, mysql.Driver, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx := conn.Context(context.Background())

	users := repo.NewUserRepository(ctx)
	password, err := testPasswordHash("secret123")
	if err != nil {
		t.Fatal(err)
	}
	uid, err := users.Insert("admin@example.com", "Admin", password, "127.0.0.1", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.UpdatePermission(uid, model.PermissionAdmin); err != nil {
		t.Fatal(err)
	}
	if err := users.UpdateVerified(uid, true); err != nil {
		t.Fatal(err)
	}

	// 全局 RedirectToSetup 现在要求 install.lock；否则 `/` 会 302 到 /setup。
	if err := service.NewOption(ctx).Set("version", update.AppVersion()); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(storage, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "install.lock"), []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}
}

// testPasswordHash 用最低 cost 生成哈希：测试只关心能否校验通过，不关心强度。
func testPasswordHash(password string) (string, error) {
	return laravelhash.Hasher{Rounds: 4}.Make(password)
}
