package auth

import (
	"crypto/rand"
	"math/big"
)

const randomAlphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// randomString 等价于 Laravel Str::random($length)：
// 从字母数字表里取 length 个密码学随机字符。
//
// 原实现依赖 Goravel 的 support/str，迁移到 laravel-go 后由本文件提供。
func randomString(length int) string {
	if length <= 0 {
		return ""
	}

	max := big.NewInt(int64(len(randomAlphabet)))
	out := make([]byte, length)
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			// crypto/rand 失败时退化到固定字符，避免 panic；
			// 该分支在正常系统上不可达。
			out[i] = randomAlphabet[0]
			continue
		}
		out[i] = randomAlphabet[n.Int64()]
	}

	return string(out)
}
