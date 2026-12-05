package controllers

import (
	"context"

	"go.laravel.com/mail"
)

// sendMail 发送 HTML 邮件；未配置 SMTP 时 transport 返回明确错误，
// 调用方据此渲染 auth.forgot.failed 之类的提示。
func sendMail(ctx context.Context, to, subject, html string) error {
	return mail.Send(ctx, &mail.Message{
		To:      []mail.Address{{Email: to}},
		Subject: subject,
		HTML:    html,
	})
}
