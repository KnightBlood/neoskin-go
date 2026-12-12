package plugin

import "testing"

func TestSatisfies(t *testing.T) {
	cases := []struct {
		version, constraint string
		want                bool
	}{
		{"1.2.3", "1.2.3", true},
		{"1.2.4", "1.2.3", false},
		{"1.2.3", "*", true},
		{"1.9.0", "^1.2.3", true},
		{"2.0.0", "^1.2.3", false},
		{"0.2.9", "^0.2.3", true},
		{"0.3.0", "^0.2.3", false},
		{"1.2.9", "~1.2.3", true},
		{"1.3.0", "~1.2.3", false},
		{"1.2.3", ">=1.0.0", true},
		{"0.9.9", ">=1.0", false},
		{"1.0.0", ">=1.0.0 <2.0.0", true},
		{"2.0.0", ">=1.0.0 <2.0.0", false},
		{"2.1.0", "^1.0 || ^2.0", true},
		{"6.0.11_patch", "^6.0", true},
		{"6.0.11", "6.0.11_patch", true},
		{"1.2.3", ">= 1.0", true}, // 运算符与版本拆开写
		{"0.9.9", ">= 1.0", false},
		{"1.5.0", ">= 1.0 < 2.0", true},
		{"2.5.0", ">= 1.0 < 2.0", false},
		{"", "*", true},
	}
	for _, c := range cases {
		if got := Satisfies(c.version, c.constraint); got != c.want {
			t.Errorf("Satisfies(%q, %q) = %v, want %v", c.version, c.constraint, got, c.want)
		}
	}
}

func TestUnsatisfied(t *testing.T) {
	m := &Manager{}
	enabled := map[string]string{"foo": "1.2.0"}

	require := map[string]any{
		"blessing-skin-server": ">=6.0.0",
		"php":                  ">=8.0", // 跳过
		"foo":                  "^1.5",  // 已启用但版本过低
		"bar":                  "^1.0",  // 未安装
		"baz":                  "^2.0",  // 已满足
	}
	enabled["baz"] = "2.3.1"

	got := m.Unsatisfied(require, "6.0.11_patch", enabled)

	if _, ok := got["php"]; ok {
		t.Error("php must be skipped, not reported")
	}
	if _, ok := got["blessing-skin-server"]; ok {
		t.Error("app version satisfies >=6.0.0, must not be reported")
	}
	if _, ok := got["baz"]; ok {
		t.Error("baz 2.3.1 satisfies ^2.0, must not be reported")
	}
	d, ok := got["foo"]
	if !ok {
		t.Fatal("foo ^1.5 vs installed 1.2.0 must be unsatisfied")
	}
	if d.Version == nil || *d.Version != "1.2.0" {
		t.Errorf("foo detail version = %v, want 1.2.0", d.Version)
	}
	if d.Constraint != "^1.5" {
		t.Errorf("foo constraint = %q, want ^1.5", d.Constraint)
	}
	d, ok = got["bar"]
	if !ok {
		t.Fatal("bar not installed must be unsatisfied")
	}
	if d.Version != nil {
		t.Errorf("bar missing dependency version = %v, want nil", *d.Version)
	}

	// 核心版本不满足时报告。
	got = m.Unsatisfied(map[string]any{"blessing-skin-server": ">=7.0"}, "6.0.11_patch", enabled)
	if _, ok := got["blessing-skin-server"]; !ok {
		t.Error("app 6.0.11 fails >=7.0, must be unsatisfied")
	}
}

func TestConflictsFromEnchants(t *testing.T) {
	m := &Manager{}
	enabled := map[string]string{"rival": "3.1.0", "friend": "1.0.0"}
	enchants := map[string]any{
		"conflicts": map[string]any{
			"rival":  "^3.0", // 已启用且命中 → 冲突
			"friend": "^2.0", // 已启用但不命中 → 无冲突
			"ghost":  "*",    // 未启用 → 无冲突
		},
	}
	got := m.ConflictsFromEnchants(enchants, enabled)
	if _, ok := got["rival"]; !ok {
		t.Error("rival 3.1.0 hits ^3.0, must be a conflict")
	}
	if _, ok := got["friend"]; ok {
		t.Error("friend 1.0.0 misses ^2.0, not a conflict")
	}
	if _, ok := got["ghost"]; ok {
		t.Error("ghost not enabled, not a conflict")
	}
	if len(m.ConflictsFromEnchants(nil, enabled)) != 0 {
		t.Error("nil enchants must yield no conflicts")
	}
}

func TestFormatUnresolved(t *testing.T) {
	m := &Manager{}
	// installed 回调返回插件标题（与 controller 的 installedTitles 语义一致）。
	installed := map[string]string{"MyPlugin": "Magic Plugin"}
	translate := func(key string, params map[string]string) string {
		switch key {
		case "admin.plugins.operations.unsatisfied.version":
			return "version:" + params["title"] + ":" + params["constraint"]
		case "admin.plugins.operations.unsatisfied.disabled":
			return "disabled:" + params["name"]
		case "admin.plugins.operations.unsatisfied.conflict":
			return "conflict:" + params["title"]
		}
		return key
	}
	lookup := func(name string) string { return installed[name] }

	old := "1.2.0"
	unsatisfied := map[string]Dependency{
		"foo":     {Version: &old, Constraint: "^2.0"},
		"missing": {Version: nil, Constraint: "^1.0"},
	}
	conflicts := map[string]Dependency{
		"MyPlugin": {Version: &old, Constraint: "*"},
	}
	got := m.FormatUnresolved(unsatisfied, conflicts, lookup, translate)
	// 顺序：先 unsatisfied（按名字升序 foo < missing），后 conflicts。
	want := []string{
		"version:foo:^2.0",
		"disabled:missing",
		"conflict:Magic Plugin",
	}
	if len(got) != len(want) {
		t.Fatalf("got %v (%d), want %v (%d)", got, len(got), want, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("reason[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
