package plugin

import "strings"

// 极简 semver 约束判定，只覆盖插件 package.json 里会出现的写法。
//
// PHP 用 composer/semver 的 Semver::satisfies()；Go 端与 Rust 端口
// （support/semver.rs）严格对齐，保证四端口依赖判定行为一致：
// 支持 ^ ~ >= > <= < = * 精确版本，空格分隔「与」、|| 分隔「或」。
// 预发布标签（-beta.1）、_patch / +build 后缀一律截断到前三段数字。

type semverTuple struct {
	major, minor, patch uint64
}

func (v semverTuple) cmp(o semverTuple) int {
	for _, pair := range [][2]uint64{{v.major, o.major}, {v.minor, o.minor}, {v.patch, o.patch}} {
		if pair[0] > pair[1] {
			return 1
		}
		if pair[0] < pair[1] {
			return -1
		}
	}
	return 0
}

// parseSemver 把 "6.0.11_patch" / "1.2.3-beta.1" / "v1.2" 解析成三元组。
func parseSemver(raw string) semverTuple {
	text := strings.TrimLeft(strings.TrimSpace(raw), "vV")
	if i := strings.IndexAny(text, "-+_"); i >= 0 {
		text = text[:i]
	}
	parts := strings.Split(text, ".")
	var result [3]uint64
	for i := 0; i < 3 && i < len(parts); i++ {
		digits := parts[i]
		end := 0
		for end < len(digits) && digits[end] >= '0' && digits[end] <= '9' {
			end++
		}
		var value uint64
		for _, c := range []byte(digits[:end]) {
			value = value*10 + uint64(c-'0')
		}
		result[i] = value
	}
	return semverTuple{result[0], result[1], result[2]}
}

// Satisfies 判断 version 是否满足 constraint（constraint 为空视为满足）。
func Satisfies(version, constraint string) bool {
	v := parseSemver(version)
	c := strings.TrimSpace(constraint)
	if c == "" {
		return true
	}
	for _, alternative := range strings.Split(c, "||") {
		if matchesAll(v, strings.TrimSpace(alternative)) {
			return true
		}
	}
	return false
}

// matchesAll：空格分隔的多个比较式必须同时成立。
func matchesAll(v semverTuple, alternative string) bool {
	if alternative == "" || alternative == "*" || alternative == "x" {
		return true
	}
	joined := strings.ReplaceAll(alternative, "> =", ">=")
	joined = strings.ReplaceAll(joined, "< =", "<=")
	for _, part := range mergeOperators(strings.Fields(joined)) {
		if !matchesOne(v, part) {
			return false
		}
	}
	return true
}

// operatorOnly 是「只写了运算符、版本被空格拆开」的裸 token，例如 ">= 1.0"。
var operatorOnly = map[string]bool{
	">=": true, "<=": true, ">": true, "<": true, "=": true, "^": true, "~": true,
}

// mergeOperators 把裸运算符与紧随其后的版本合并（">= 1.0"→">=1.0"），
// 与 PHP composer/semver 一致；两个独立比较式之间的空格照常保留。
func mergeOperators(fields []string) []string {
	merged := make([]string, 0, len(fields))
	for i := 0; i < len(fields); i++ {
		if operatorOnly[fields[i]] && i+1 < len(fields) {
			merged = append(merged, fields[i]+fields[i+1])
			i++
			continue
		}
		merged = append(merged, fields[i])
	}
	return merged
}

func matchesOne(v semverTuple, part string) bool {
	if part == "*" || part == "x" {
		return true
	}
	// 前缀顺序很重要：">=" 必须在 ">" 之前匹配。
	for _, op := range []struct {
		prefix string
		kind   compareKind
	}{
		{">=", kindAtLeast}, {"<=", kindAtMost}, {">", kindGreater},
		{"<", kindLess}, {"=", kindEqual}, {"^", kindCaret}, {"~", kindTilde},
	} {
		if strings.HasPrefix(part, op.prefix) {
			return compareSemver(v, parseSemver(part[len(op.prefix):]), op.kind)
		}
	}
	return compareSemver(v, parseSemver(part), kindEqual)
}

type compareKind int

const (
	kindAtLeast compareKind = iota
	kindAtMost
	kindGreater
	kindLess
	kindEqual
	kindCaret
	kindTilde
)

func compareSemver(v, target semverTuple, kind compareKind) bool {
	c := v.cmp(target)
	switch kind {
	case kindAtLeast:
		return c >= 0
	case kindAtMost:
		return c <= 0
	case kindGreater:
		return c > 0
	case kindLess:
		return c < 0
	case kindEqual:
		return c == 0
	case kindCaret:
		switch {
		case target.major > 0:
			return v.major == target.major && c >= 0
		case target.minor > 0:
			return v.major == 0 && v.minor == target.minor && c >= 0
		default:
			return c == 0
		}
	case kindTilde:
		return v.major == target.major && v.minor == target.minor && c >= 0
	}
	return false
}
