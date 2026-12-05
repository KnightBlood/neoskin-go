// Package php 提供与 PHP 侧保持一致的时间与摘要辅助。
//
// 密码哈希不在这里实现：统一走框架的 go.laravel.com/hash（同为 bcrypt，
// 输出 $2y$ 前缀，校验兼容 $2a$/$2b$），见各控制器与测试的调用。
package php

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
	_ "time/tzdata"
)

var shanghai = mustLocation("Asia/Shanghai")

func mustLocation(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}

	return location
}

// Now 返回 PHP 的 date('Y-m-d H:i:s')（Asia/Shanghai）。
func Now() string {
	return time.Now().In(shanghai).Format("2006-01-02 15:04:05")
}

// Format 格式化时间（PHP Y-m-d H:i:s）。
func Format(value time.Time) string {
	return value.In(shanghai).Format("2006-01-02 15:04:05")
}

// Sha256Hex 返回小写 SHA-256 十六进制（纹理 hash）。
func Sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
