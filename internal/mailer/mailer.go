// Package mailer 提供框架邮件系统的 SMTP transport。
//
// 发送走 go.laravel.com/mail 的 Mailable/Message 门面；这里只保留应用真正
// 需要的部分：把框架渲染好的 *mail.Email 按 .env 里的 MAIL_* 配置投递出去
// （net/smtp）。未配置 MAIL_HOST 时返回明确错误，调用方据此给出
// auth.forgot.failed 之类的提示，与旧实现一致。
//
// 有意保持旧实现的线上行为：HTML 存在时按 text/html 发送（框架生成的
// 纯文本替代正文不投递），邮件头不做 RFC 2047 编码。
package mailer

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/smtp"
	"strconv"
	"strings"

	"go.laravel.com/mail"

	"neoskin/internal/runtime"
)

// ErrUnconfigured 表示 MAIL_HOST 未配置，SMTP 无法投递。
var ErrUnconfigured = errors.New("mail transport is not configured")

// SMTP 是框架 mail.Transport 的 SMTP 实现（驱动名 "smtp"）。
type SMTP struct{}

// Send 投递一封框架渲染好的邮件。
func (SMTP) Send(_ context.Context, email *mail.Email) error {
	host := runtime.Env("MAIL_HOST")
	if host == "" {
		return ErrUnconfigured
	}

	port := envInt("MAIL_PORT", 587)
	username := runtime.Env("MAIL_USERNAME")
	password := runtime.Env("MAIL_PASSWORD")
	from := email.From.Email
	if from == "" {
		from = envOr("MAIL_FROM_ADDRESS", "hello@example.com")
	}
	encryption := strings.ToLower(envOr("MAIL_ENCRYPTION", ""))

	recipients := addressesOf(email.To, email.CC, email.BCC)
	if len(recipients) == 0 {
		return errors.New("mail: the email has no recipients")
	}

	message := buildMessage(email, from)

	var auth smtp.Auth
	if username != "" {
		auth = smtp.PlainAuth("", username, password, host)
	}

	// 465 走隐式 TLS；587/25 走 STARTTLS（由 smtp.SendMail 自动升级）。
	if encryption == "ssl" || encryption == "tls" || port == 465 {
		return sendTLS(net.JoinHostPort(host, strconv.Itoa(port)), host, auth, from, recipients, message)
	}

	return smtp.SendMail(net.JoinHostPort(host, strconv.Itoa(port)), auth, from, recipients, message)
}

func sendTLS(address, host string, auth smtp.Auth, from string, recipients []string, message []byte) error {
	conn, err := tls.Dial("tcp", address, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	if err != nil {
		return err
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()

	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(message); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}

	return client.Quit()
}

// buildMessage 把框架的 *mail.Email 编成裸 SMTP 报文（与旧实现同格式）。
func buildMessage(email *mail.Email, fromAddress string) []byte {
	headers := []string{
		"From: " + fromHeaderName(email) + " <" + fromAddress + ">",
		"To: " + strings.Join(addressesOf(email.To), ", "),
		"Subject: " + email.Subject,
		"MIME-Version: 1.0",
	}

	if email.HTML != "" {
		headers = append(headers, "Content-Type: text/html; charset=UTF-8")
	} else {
		headers = append(headers, "Content-Type: text/plain; charset=UTF-8")
	}
	headers = append(headers, "Auto-Submitted: auto-generated")

	body := email.HTML
	if body == "" {
		body = email.Text
	}

	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + body)
}

// fromHeaderName 取发件人显示名（框架已按 MAIL_FROM_NAME 配置）。
func fromHeaderName(email *mail.Email) string {
	if email.From.Name != "" {
		return email.From.Name
	}

	return envOr("MAIL_FROM_NAME", "NeoSkin")
}

func addressesOf(lists ...[]mail.Address) []string {
	var addresses []string
	for _, list := range lists {
		for _, address := range list {
			if address.Email != "" {
				addresses = append(addresses, address.Email)
			}
		}
	}

	return addresses
}

func envOr(key, fallback string) string {
	if value := runtime.Env(key); value != "" {
		return value
	}

	return fallback
}

func envInt(key string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(runtime.Env(key)))
	if err != nil {
		return fallback
	}

	return value
}
