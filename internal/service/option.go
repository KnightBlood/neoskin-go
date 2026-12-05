package service

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"go.laravel.com/db"

	models "neoskin/models"
)

// Option 是 options 表的配置服务（带进程内缓存）。
//
// 与仓储一样是请求级对象：构造时传入请求（或命令）上下文，首次读取时用
// 框架的查询构造器一次性载入全部配置。
type Option struct {
	ctx context.Context

	mu     sync.RWMutex
	loaded bool
	items  map[string]string
}

// NewOption 构造配置服务；ctx 为 nil 时只返回默认值（模板兜底场景）。
func NewOption(ctx context.Context) *Option {
	return &Option{ctx: ctx, items: map[string]string{}}
}

// Defaults 对应 config/options.php 中与注册/登录相关的默认值。
var Defaults = map[string]string{
	"register_with_player_name": "true",
	"regs_per_ip":               "3",
	"player_name_rule":          "official",
	"player_name_length_min":    "3",
	"player_name_length_max":    "16",
	"user_initial_score":        "1000",
	"recaptcha_sitekey":         "",
	"recaptcha_secretkey":       "",
	"sign_score":                "10,100",
	"sign_after_zero":           "false",
	"sign_gap_time":             "24",
	"score_per_storage":         "true",
	"score_per_player":          "100",
}

func (o *Option) load() {
	if o == nil || o.ctx == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.loaded {
		return
	}
	o.loaded = true

	rows, err := db.Table("options").Select("option_name", "option_value").Get[models.Option](o.ctx)
	if err != nil {
		return
	}
	for _, row := range rows {
		o.items[row.OptionName] = row.OptionValue
	}
}

// Get 读取配置值，缺失时回落到默认值。
func (o *Option) Get(key string) string {
	o.load()
	o.mu.RLock()
	value, ok := o.items[key]
	o.mu.RUnlock()
	if ok {
		return value
	}

	if fallback, ok := Defaults[key]; ok {
		return fallback
	}

	return ""
}

// Bool 读取布尔配置（兼容 PHP 的 true/false/1/0/on/off/yes）。
func (o *Option) Bool(key string, fallback bool) bool {
	value := strings.ToLower(strings.Trim(o.Get(key), "()"))
	if value == "" {
		return fallback
	}

	return value == "true" || value == "1" || value == "yes" || value == "on"
}

// Int 读取整数配置。
func (o *Option) Int(key string, fallback int) int {
	value, err := strconv.Atoi(o.Get(key))
	if err != nil {
		return fallback
	}

	return value
}

// Set 更新内存并写库（管理员配置用）。
func (o *Option) Set(key, value string) error {
	o.load()
	o.mu.Lock()
	o.items[key] = value
	o.mu.Unlock()

	if o.ctx == nil {
		return nil
	}

	affected, err := db.Table("options").
		WhereEq("option_name", key).
		Update(o.ctx, db.Values{"option_value": value})
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}

	return db.Table("options").Insert(o.ctx, db.Values{
		"option_name":  key,
		"option_value": value,
	})
}

// Forget 清空进程内缓存（测试用）。
func (o *Option) Forget() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.loaded = false
	o.items = map[string]string{}
}
