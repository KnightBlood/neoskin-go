package auth

import "go.laravel.com/str"

// randomString 等价于 Laravel Str::random($length)：从字母数字表里取 length 个
// 密码学随机字符。直接复用框架的 go.laravel.com/str，避免重复实现。
func randomString(length int) string {
	return str.Random(length)
}
