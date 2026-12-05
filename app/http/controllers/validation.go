package controllers

import (
	httpctx "neoskin/app/http/httpctx"

	"neoskin/internal/i18n"
	"neoskin/internal/service"
)

// vMsg 按 Laravel Validator::makeReplacements 的语义生成校验消息：
// 文案取自 resources/lang/<locale>/validation.yml，`:attribute` 使用
// validation.attributes 中的友好名称（未定义时保留原始字段名），其余占位符
// 由 params 以 key/value 交替传入（如 "min", "8", "max", "16"）。
func vMsg(ctx httpctx.Context, rule, field string, params ...string) string {
	return validationMessage(translatorFor(ctx), rule, field, params...)
}

// validationMessage 是 vMsg 的纯函数核心（便于单测）。
func validationMessage(translator *i18n.Translator, rule, field string, params ...string) string {
	attribute := translator.Trans("validation.attributes." + field)
	if attribute == "" {
		attribute = field
	}
	pairs := map[string]string{"attribute": attribute}
	for index := 0; index+1 < len(params); index += 2 {
		pairs[params[index]] = params[index+1]
	}
	return translator.Trans("validation."+rule, pairs)
}

// vCaptcha 对应 PHP Rules\Captcha::message：配置了 reCAPTCHA secret 时用
// validation.recaptcha，否则用 validation.captcha。
func vCaptcha(ctx httpctx.Context, options *service.Option) string {
	if options != nil && options.Get("recaptcha_secretkey") != "" {
		return vMsg(ctx, "recaptcha", "captcha")
	}
	return vMsg(ctx, "captcha", "captcha")
}
