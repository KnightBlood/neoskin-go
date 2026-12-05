package e2e

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"strings"
	"testing"
	"time"

	"neoskin/tests/support"
)

// TestRegisterValidation 校验 POST /auth/register 走框架校验引擎后的 422 响应：
//
//   - 字段顺序沿用 PHP 的规则数组（email → password → captcha → player_name），
//     因此 message 的首条错误是 email，而不是按字段名字母序取到的 captcha；
//   - 每条消息仍由 resources/lang 的 validation.yml 本地化；
//   - unique:users 等数据库规则在请求上下文里能取到连接（否则会 500）。
func TestRegisterValidation(t *testing.T) {
	server := support.Start(t)
	base := server.BaseURL

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		Jar:     jar,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	page, err := client.Get(base + "/auth/register")
	if err != nil {
		t.Fatalf("GET /auth/register: %v", err)
	}
	body, _ := io.ReadAll(page.Body)
	_ = page.Body.Close()
	match := regexp.MustCompile(`name="csrf-token" content="([^"]+)"`).FindStringSubmatch(string(body))
	if len(match) != 2 {
		t.Fatal("csrf token not found on register page")
	}
	token := match[1]

	post := func(payload string) (int, map[string][]string, string) {
		request, err := http.NewRequest(http.MethodPost, base+"/auth/register?lang=en",
			strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json")
		request.Header.Set("X-CSRF-TOKEN", token)
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		var parsed struct {
			Message string              `json:"message"`
			Errors  map[string][]string `json:"errors"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatalf("decode: %v body=%s", err, raw)
		}
		return response.StatusCode, parsed.Errors, parsed.Message
	}

	t.Run("empty form keeps PHP rule order", func(t *testing.T) {
		status, fieldErrors, message := post(`{}`)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("status=%d want 422", status)
		}
		// PHP：email、password、captcha、player_name 四条 required。
		want := "The email field is required. (and 3 more errors)"
		if message != want {
			t.Fatalf("message=%q want=%q", message, want)
		}
		for _, field := range []string{"email", "password", "captcha", "player_name"} {
			if len(fieldErrors[field]) == 0 {
				t.Fatalf("missing errors for %q: %v", field, fieldErrors)
			}
		}
	})

	t.Run("min.string and unique rule run on request context", func(t *testing.T) {
		status, fieldErrors, message := post(`{"email":"fresh@example.com","password":"123","player_name":"abcd"}`)
		// 密码过短 + 验证码必填；unique:users 通过（该邮箱未注册），不会 500。
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("status=%d want 422", status)
		}
		want := "The password must be at least 8 characters. (and 1 more error)"
		if message != want {
			t.Fatalf("message=%q want=%q", message, want)
		}
		if len(fieldErrors["password"]) == 0 {
			t.Fatalf("missing password error: %v", fieldErrors)
		}
		if len(fieldErrors["email"]) != 0 {
			t.Fatalf("email should pass: %v", fieldErrors["email"])
		}
	})
}
