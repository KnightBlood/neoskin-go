package controllers

import (
	"neoskin/internal/mailer"
)

// sendMail 发送 HTML 邮件；未配置 SMTP 时 mailer 会返回明确错误。
func sendMail(to, subject, html string) error {
	return mailer.Send(to, subject, html)
}
