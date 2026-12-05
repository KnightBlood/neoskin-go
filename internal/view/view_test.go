// Package view 的模板渲染测试改由框架 view 引擎承载（bootstrap 注册
// ViewFuncs，页面渲染由 tests/e2e 覆盖）。这里只保留纯函数测试。
package view

import (
	"testing"
)

func TestThemeColorAndAssets(t *testing.T) {
	if got := ThemeColor("navy"); got != "#001f3f" {
		t.Fatalf("ThemeColor(navy) = %q", got)
	}
	if got := ThemeColor("unknown"); got != "#007bff" {
		t.Fatalf("ThemeColor(unknown) = %q", got)
	}
	if got := ColorMode("light"); got != "light" {
		t.Fatalf("ColorMode(light) = %q", got)
	}
	if got := ColorMode("navy"); got != "dark" {
		t.Fatalf("ColorMode(navy) = %q", got)
	}
	if got := AssetURL("", "app.js"); got != "/app/app.js" {
		t.Fatalf("AssetURL = %q", got)
	}
	if got := AssetURL("https://cdn.example.com", "app.js"); got != "https://cdn.example.com/app/app.js" {
		t.Fatalf("AssetURL(cdn) = %q", got)
	}
	if got := Pairs([]string{"name", "Steve"}); got["name"] != "Steve" {
		t.Fatalf("Pairs = %v", got)
	}
}
