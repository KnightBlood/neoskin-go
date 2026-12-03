// Package mailer 发送纯 HTML 邮件。
//
// 原实现依赖 Goravel 的 Mail 门面；迁移到 laravel-go 后这里只保留应用真正
// 需要的部分：用 net/smtp 按 .env 里的 MAIL_* 配置投递。未配置 MAIL_HOST 时
// 直接返回错误，与原实现的降级行为一致。
package mailer

import (
	"crypto/tls"
	"errors"
	"net"
	"net/smtp"
	"os"
	"strconv"
	"strings"
)

// Send 发送一封 HTML 邮件。
func Send(to, subject, html string) error {
	host := os.Getenv("MAIL_HOST")
	if host == "" {
		return errors.New("mail transport is not configured")
	}

	port := envInt("MAIL_PORT", 587)
	username := os.Getenv("MAIL_USERNAME")
	password := os.Getenv("MAIL_PASSWORD")
	fromAddress := envOr("MAIL_FROM_ADDRESS", "hello@example.com")
	fromName := envOr("MAIL_FROM_NAME", "NeoSkin")
	encryption := strings.ToLower(envOr("MAIL_ENCRYPTION", ""))

	address := net.JoinHostPort(host, strconv.Itoa(port))
	message := buildMessage(fromAddress, fromName, to, subject, html)

	var auth smtp.Auth
	if username != "" {
		auth = smtp.PlainAuth("", username, password, host)
	}

	// 465 走隐式 TLS；587/25 走 STARTTLS（由 smtp.SendMail 自动升级）。
	if encryption == "ssl" || encryption == "tls" || port == 465 {
		return sendTLS(address, host, auth, fromAddress, to, message)
	}

	return smtp.SendMail(address, auth, fromAddress, []string{to}, message)
}

func sendTLS(address, host string, auth smtp.Auth, from, to string, message []byte) error {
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
	if err := client.Rcpt(to); err != nil {
		return err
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

func buildMessage(fromAddress, fromName, to, subject, html string) []byte {
	headers := []string{
		"From: " + fromName + " <" + fromAddress + ">",
		"To: " + to,
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=UTF-8",
		"Auto-Submitted: auto-generated",
	}

	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + html)
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}

func envInt(key string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil {
		return fallback
	}

	return value
}
