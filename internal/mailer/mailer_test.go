package mailer

import (
	"errors"
	"strings"
	"testing"

	"go.laravel.com/mail"
)

func TestBuildMessageKeepsLegacyWireFormat(t *testing.T) {
	email := &mail.Email{
		From:    mail.Address{Name: "NeoSkin", Email: "hello@example.com"},
		To:      []mail.Address{{Email: "user@example.com"}},
		Subject: "重置密码",
		HTML:    "<p>hello</p>",
		Text:    "hello", // 框架自动生成的纯文本替代正文；HTML 存在时不投递。
	}

	message := string(buildMessage(email, email.From.Email))

	// 与旧实现一致的报文形状：text/html、无 RFC 2047 编码、Auto-Submitted。
	for _, want := range []string{
		"From: NeoSkin <hello@example.com>\r\n",
		"To: user@example.com\r\n",
		"Subject: 重置密码\r\n",
		"Content-Type: text/html; charset=UTF-8\r\n",
		"Auto-Submitted: auto-generated\r\n",
		"\r\n\r\n<p>hello</p>",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("message missing %q:\n%s", want, message)
		}
	}
	if strings.Contains(message, "text/plain") {
		t.Fatalf("text alternative must not be delivered when HTML exists:\n%s", message)
	}
}

func TestBuildMessagePlainTextOnly(t *testing.T) {
	email := &mail.Email{
		From: mail.Address{Email: "hello@example.com"},
		To:   []mail.Address{{Email: "user@example.com"}},
		Text: "plain",
	}

	if message := string(buildMessage(email, email.From.Email)); !strings.Contains(message, "Content-Type: text/plain; charset=UTF-8") {
		t.Fatalf("plain-text email should use text/plain:\n%s", message)
	}
}

func TestSMTPRejectsUnconfiguredHost(t *testing.T) {
	t.Setenv("MAIL_HOST", "")

	if err := (SMTP{}).Send(t.Context(), &mail.Email{To: []mail.Address{{Email: "user@example.com"}}}); !errors.Is(err, ErrUnconfigured) {
		t.Fatalf("want ErrUnconfigured, got %v", err)
	}
}

func TestSMTPRejectsMissingRecipients(t *testing.T) {
	t.Setenv("MAIL_HOST", "smtp.example.com")

	if err := (SMTP{}).Send(t.Context(), &mail.Email{}); err == nil || strings.Contains(err.Error(), "not configured") {
		t.Fatalf("want recipient error, got %v", err)
	}
}
