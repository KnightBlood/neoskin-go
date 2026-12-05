package controllers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	httpctx "neoskin/app/http/httpctx"
	"neoskin/internal/service"
)

// 本文件把 Laravel 的校验引擎（go.laravel.com/validation）接到控制器上：
//
//   - 规则判定、隐式规则（required）失败后不再执行同字段其余规则、字段顺序
//     都由框架负责，行为与 PHP 的 Illuminate\Validation\Validator 一致；
//   - 文案仍由 vMsg 从 resources/lang/<locale>/validation.yml 读取，因此 422
//     JSON 与 PHP 逐字相同；
//   - 响应体沿用 validationFailed 的形状：
//     {"message": "<首条错误>[ (and N more errors)]", "errors": {"field": [...]}}
//
// 用法：
//
//	vr := vRules(ctx)
//	var form struct {
//		Email    string
//		Password string
//	}
//	errs, err := vForm(ctx, &form,
//		rule.Field(&form.Email, vr.Required("email"), vr.Email("email")),
//		rule.Field(&form.Password, vr.Required("password"), vr.MinString("password", 8)),
//	)
//	if err != nil {
//		return ctx.Response().String(http.StatusInternalServerError, err.Error())
//	}
//	if len(errs) > 0 {
//		return vFailed(ctx, errs)
//	}
type vRuleSet struct {
	ctx httpctx.Context
}

// vRules 返回绑定当前请求（决定语言与数据库连接）的规则构造器。
func vRules(ctx httpctx.Context) vRuleSet { return vRuleSet{ctx: ctx} }

// text 返回规则消息模板，交由框架替换 :attribute 等占位符。
func (v vRuleSet) text(key, field string) string { return vMsg(v.ctx, key, field) }

// textWith 返回带附加占位符（如 :min、:max、:size）的规则消息。
func (v vRuleSet) textWith(key, field string, params ...string) string {
	return vMsg(v.ctx, key, field, params...)
}

// Required 对应 PHP 的 required。
func (v vRuleSet) Required(field string) validation.Rule {
	return rule.Required.Message(v.text("required", field))
}

// Email 对应 email。
func (v vRuleSet) Email(field string) validation.Rule {
	return rule.Email.Message(v.text("email", field))
}

// Integer 对应 integer。
func (v vRuleSet) Integer(field string) validation.Rule {
	return rule.Integer.Message(v.text("integer", field))
}

// Boolean 对应 boolean。
func (v vRuleSet) Boolean(field string) validation.Rule {
	return rule.Boolean.Message(v.text("boolean", field))
}

// URL 对应 url。
func (v vRuleSet) URL(field string) validation.Rule {
	return rule.URL.Message(v.text("url", field))
}

// Confirmed 对应 confirmed（同字段的 <field>_confirmation）。
func (v vRuleSet) Confirmed(field string) validation.Rule {
	return rule.Confirmed.Message(v.text("confirmed", field))
}

// In 对应 in:a,b,c。
func (v vRuleSet) In(field string, values ...string) validation.Rule {
	return rule.In(values...).Message(v.text("in", field))
}

// MinString 对应字符串语义的 min:N（按字符数计）。
func (v vRuleSet) MinString(field string, min int) validation.Rule {
	text := strconv.Itoa(min)
	return rule.Min(min).Message(v.textWith("min.string", field, "min", text))
}

// MaxString 对应字符串语义的 max:N（按字符数计）。
func (v vRuleSet) MaxString(field string, max int) validation.Rule {
	text := strconv.Itoa(max)
	return rule.Max(max).Message(v.textWith("max.string", field, "max", text))
}

// SizeString 对应字符串语义的 size:N（按字符数计）。
func (v vRuleSet) SizeString(field string, size int) validation.Rule {
	text := strconv.Itoa(size)
	return rule.Size(size).Message(v.textWith("size.string", field, "size", text))
}

// Unique 对应 unique:<table>,<column>。
func (v vRuleSet) Unique(field, table, column string) validation.Rule {
	return rule.Unique(table, column).Message(v.text("unique", field))
}

// Exists 对应 exists:<table>,<column>。
func (v vRuleSet) Exists(field, table, column string) validation.Rule {
	return rule.Exists(table, column).Message(v.text("exists", field))
}

// UniqueIgnoring 对应 Rule::unique('<table>')->ignore($model)：排除
// ignoreColumn = ignore 的那一行，用于编辑自身资料时放行原值。
//
// 框架的 UniqueRule.Ignore 固定比较 id 列，而本项目的 users 主键是 uid，
// 因此走 WhereGroup 显式写出不等条件。
func (v vRuleSet) UniqueIgnoring(field, table, column, ignoreColumn string, ignore any) validation.Rule {
	return rule.Unique(table, column).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.Where(ignoreColumn, "<>", ignore)
		}).
		Message(v.text("unique", field))
}

// Func 把一段判定包成规则，失败时用 message 报告。
//
// 对应 PHP 里以规则对象形式挂进 rules 数组的校验（如 Rules\PlayerName），
// 让这类检查与其余规则共享字段顺序和「隐式规则失败即止」的语义。
func (v vRuleSet) Func(message string, passes func() bool) validation.Rule {
	return rule.Func(func(context.Context, validation.Field) error {
		if passes() {
			return nil
		}
		return &validation.Failure{Message: message}
	})
}

// Captcha 对应 PHP 的 Rules\Captcha：配置了 recaptcha_secretkey 时走线上
// 校验，否则消费 session 里的本地验证码。空值由 required 报告，此处不再重复。
func (v vRuleSet) Captcha(options *service.Option, input string) validation.Rule {
	return v.Func(vCaptcha(v.ctx, options), func() bool {
		return verifyCaptcha(v.ctx, options, input)
	})
}

// PlayerName 对应 PHP 的 Rules\PlayerName，按 player_name_rule 选择
// official / cjk / custom 正则，消息取自 user.player.player-name-rule.*。
func (v vRuleSet) PlayerName(options *service.Option, name string) validation.Rule {
	return v.Func(playerNameRuleMessage(v.ctx, options), func() bool {
		return playerNameAllowed(options, name)
	})
}

// vForm 用框架校验 target 的字段值（不走请求绑定，值由handler 自行填充），
// 返回按结构体声明顺序排列的错误。
func vForm(ctx httpctx.Context, target any, fields ...validation.FieldRules) (validation.Errors, error) {
	return validation.Validator{}.Validate(ctx.Raw(), validation.Input{
		Target: target,
		Fields: fields,
	})
}

// vFailed 把框架 Errors 渲染成与 Laravel ValidationException 一致的 422 JSON。
// 首条消息取字段声明顺序中的第一条（与 PHP 规则数组顺序一致）。
func vFailed(ctx httpctx.Context, errs validation.Errors) *web.Response {
	fields := make(map[string][]string, len(errs))
	first := ""
	total := 0
	for _, entry := range errs {
		if len(entry.Messages) == 0 {
			continue
		}
		fields[entry.Field] = entry.Messages
		if first == "" {
			first = entry.Messages[0]
		}
		total += len(entry.Messages)
	}

	return ctx.Response().Json(http.StatusUnprocessableEntity, httpctx.Json{
		"message": summarize(first, total),
		"errors":  fields,
	})
}

// vFailOne 是规则之外的人工判断（如查库后才发现的问题）生成单字段 422 的快捷
// 方式，响应形状与 vFailed 完全一致。
func vFailOne(ctx httpctx.Context, field, message string) *web.Response {
	return vFailed(ctx, validation.Errors{{Field: field, Messages: []string{message}}})
}

// summarize 复刻 ValidationException::summarize：多于一条错误时追加
// "(and :count more errors)"。语言包未提供该文案的翻译，PHP 同样保持英文。
func summarize(first string, total int) string {
	if total <= 1 {
		return first
	}
	plural := "errors"
	if total-1 == 1 {
		plural = "error"
	}
	return fmt.Sprintf("%s (and %d more %s)", first, total-1, plural)
}
