package httpctx

import (
	"fmt"
	"strconv"
	"strings"
)

// toInt 把任意输入值转成 int，无法解析时返回 0（与 Goravel 的 InputInt 一致）。
func toInt(value any) int {
	switch typed := value.(type) {
	case nil:
		return 0
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case bool:
		if typed {
			return 1
		}
		return 0
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0
		}
		return parsed
	}

	parsed, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(value)))
	if err != nil {
		return 0
	}

	return parsed
}

// toText 把任意输入值转成字符串。
func toText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case []byte:
		return string(typed)
	case float64:
		// JSON 数字默认解成 float64，整数值不应显示成 1.000000。
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	}

	return fmt.Sprint(value)
}
