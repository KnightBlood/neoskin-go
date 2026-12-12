package plugin

import "strings"

// Dependency 对应 PHP getUnsatisfied / getConflicts 返回的一项：
// {version, constraint}。未安装的依赖 version 为 nil（JSON null）。
type Dependency struct {
	Version    *string `json:"version"`
	Constraint string  `json:"constraint"`
}

// EnabledVersions 返回「已启用插件」的名字到版本映射，供依赖求解比对约束。
func (m *Manager) EnabledVersions() (map[string]string, error) {
	all, err := m.All()
	if err != nil {
		return nil, err
	}
	result := map[string]string{}
	for _, item := range all {
		if item.Enabled && item.Manifest.Name != "" {
			result[item.Manifest.Name] = item.Manifest.Version
		}
	}
	return result, nil
}

// requireMap 把 require（JSON 里 name→constraint）规范化成字符串约束表。
// 约束值非字符串（少见）时按 "*" 处理，与 Rust 端 as_str().unwrap_or("*") 一致。
func requireMap(require map[string]any) map[string]string {
	out := make(map[string]string, len(require))
	for name, raw := range require {
		if s, ok := raw.(string); ok {
			out[name] = s
		} else {
			out[name] = "*"
		}
	}
	return out
}

// Unsatisfied 返回 require 里未被满足的项，语义等价 PHP PluginManager::getUnsatisfied：
//   - blessing-skin-server：与 appVersion 比对；
//   - php：本实现非 PHP 运行时，跳过（与 Rust 端口一致）；
//   - 其余：命中已启用插件则比版本，未启用记为 version=null。
func (m *Manager) Unsatisfied(require map[string]any, appVersion string, enabled map[string]string) map[string]Dependency {
	result := map[string]Dependency{}
	for name, constraint := range requireMap(require) {
		switch name {
		case "blessing-skin-server":
			if !Satisfies(appVersion, constraint) {
				v := appVersion
				result[name] = Dependency{Version: &v, Constraint: constraint}
			}
		case "php":
			// 非 PHP 运行时，跳过。
		default:
			if version, ok := enabled[name]; ok {
				if !Satisfies(version, constraint) {
					v := version
					result[name] = Dependency{Version: &v, Constraint: constraint}
				}
			} else {
				result[name] = Dependency{Version: nil, Constraint: constraint}
			}
		}
	}
	return result
}

// ConflictsFromEnchants 返回 enchants.conflicts 里与已启用插件冲突的项，
// 等价 PHP PluginManager::getConflicts。enchants 里缺失或非 map 时返回空。
func (m *Manager) ConflictsFromEnchants(enchants map[string]any, enabled map[string]string) map[string]Dependency {
	result := map[string]Dependency{}
	if enchants == nil {
		return result
	}
	raw, ok := enchants["conflicts"].(map[string]any)
	if !ok {
		return result
	}
	for name, constraint := range requireMap(raw) {
		if version, ok := enabled[name]; ok && Satisfies(version, constraint) {
			v := version
			result[name] = Dependency{Version: &v, Constraint: constraint}
		}
	}
	return result
}

// FormatUnresolved 生成人类可读的原因列表，顺序与 PHP formatUnresolved 一致：
// 先 unsatisfied 后 conflicts。installed 用来把插件名换成标题。
// 标题取插件 manifest.title（未安装或为空则退回名字）。
func (m *Manager) FormatUnresolved(
	unsatisfied map[string]Dependency,
	conflicts map[string]Dependency,
	installed func(name string) string,
	translate func(key string, params map[string]string) string,
) []string {
	versions := make([]string, 0, len(unsatisfied))
	for _, name := range sortedKeys(unsatisfied) {
		detail := unsatisfied[name]
		title := dependencyTitle(name, installed)
		if detail.Version != nil && *detail.Version != "" {
			versions = append(versions, translate("admin.plugins.operations.unsatisfied.version",
				map[string]string{"title": title, "constraint": detail.Constraint}))
		} else {
			versions = append(versions, translate("admin.plugins.operations.unsatisfied.disabled",
				map[string]string{"name": title}))
		}
	}
	for _, name := range sortedKeys(conflicts) {
		title := dependencyTitle(name, installed)
		versions = append(versions, translate("admin.plugins.operations.unsatisfied.conflict",
			map[string]string{"title": title}))
	}
	return versions
}

func dependencyTitle(name string, installed func(string) string) string {
	switch name {
	case "blessing-skin-server":
		return "Blessing Skin Server"
	case "php":
		return "PHP"
	}
	if installed != nil {
		if t := strings.TrimSpace(installed(name)); t != "" {
			return t
		}
	}
	return name
}

func sortedKeys(m map[string]Dependency) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}
