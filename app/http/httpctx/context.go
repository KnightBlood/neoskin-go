// Package httpctx 提供一层轻量适配，让原先基于 Goravel http.Context 编写的
// 控制器可以在 laravel-go 上原样运行。
//
// 这不是把 laravel-go 包成 Goravel：适配层只覆盖控制器实际用到的那部分
// API（输入读取、路由参数、会话、响应构造），业务逻辑、数据访问、模板渲染
// 全部保持原样。这样 8k 行控制器只需改 import 与函数签名，不必逐个改写，
// 迁移风险集中在少数几个方法里。
package httpctx

import (
	"net/http"
	"strings"
	"sync"

	"go.laravel.com/web"

	"neoskin/internal/auth"
)

// Context 对应 Goravel 的 http.Context。
type Context struct {
	req   *Request
	res   *Response
	scope *scope
}

type scope struct {
	mu     sync.RWMutex
	values map[any]any
}

// New 把 laravel-go 的请求包装成控制器使用的上下文。
func New(r *web.Request) Context {
	return Context{
		req:   &Request{r: r},
		scope: &scope{values: map[any]any{}},
	}
}

// Handler 把 httpctx 风格的控制器方法转成 laravel-go 的路由处理器。
func Handler(handler func(Context) *web.Response) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		return handler(New(r))
	}
}

// Request 返回请求包装。
func (c Context) Request() *Request { return c.req }

// Response 返回响应构造器。重复调用共享同一个响应对象。
func (c Context) Response() *Response {
	if c.res == nil {
		c.res = &Response{req: c.req}
	}

	return c.res
}

// Raw 暴露底层 laravel-go 请求，供 internal/auth 等原生实现使用。
func (c Context) Raw() *web.Request { return c.req.r }

// Value 读取请求级上下文值。
func (c Context) Value(key any) any {
	c.scope.mu.RLock()
	defer c.scope.mu.RUnlock()

	return c.scope.values[key]
}

// WithValue 写入请求级上下文值。
func (c Context) WithValue(key, value any) {
	c.scope.mu.Lock()
	defer c.scope.mu.Unlock()

	c.scope.values[key] = value
}

// Cookie 别名：沿用 Goravel 里 http.Cookie 的写法。
type Cookie = http.Cookie

// Request 是 Goravel 请求 API 的最小实现。
type Request struct {
	r *web.Request

	once   sync.Once
	data   map[string]any
	loaded bool
}

// Raw 暴露底层请求。
func (q *Request) Raw() *web.Request { return q.r }

// SetRaw 用新的底层请求替换包装（例如 Bearer token 解析后带回 scope）。
func (q *Request) SetRaw(r *web.Request) { q.r = r }

// input 惰性解析请求输入（JSON / 表单 / multipart），再以查询串兜底。
//
// laravel-go 的路由在进入 handler 前已经解析过 body（JSON 与 urlencoded 会
// 保留可重读的 body），这里借 BindInto 复用它的解析与类型归一化，避免自己
// 再实现一遍 multipart 与嵌套字段规则。
func (q *Request) input() map[string]any {
	q.once.Do(func() {
		q.data = map[string]any{}

		if err := q.r.BindInto(&q.data); err != nil {
			q.data = map[string]any{}
		}

		for key, values := range q.r.URL.Query() {
			if _, exists := q.data[key]; exists {
				continue
			}
			if len(values) == 1 {
				q.data[key] = values[0]
			} else if len(values) > 1 {
				q.data[key] = values
			}
		}

		q.loaded = true
	})

	return q.data
}

// Input 读取一个输入字段，缺失时返回空串（与 Goravel 的 Input 一致）。
func (q *Request) Input(key string, defaultValue ...string) string {
	value, ok := q.input()[key]
	if !ok || value == nil {
		if len(defaultValue) > 0 {
			return defaultValue[0]
		}
		return ""
	}

	text := toText(value)
	if text == "" && len(defaultValue) > 0 {
		return defaultValue[0]
	}

	return text
}

// InputInt 读取整数输入，无法解析时返回默认值。
func (q *Request) InputInt(key string, defaultValue ...int) int {
	fallback := 0
	if len(defaultValue) > 0 {
		fallback = defaultValue[0]
	}

	value, ok := q.input()[key]
	if !ok || value == nil {
		return fallback
	}

	text := toText(value)
	if text == "" {
		return fallback
	}

	return toInt(value)
}

// InputArray 读取数组输入（多选、重复键）。
func (q *Request) InputArray(key string) []string {
	switch value := q.input()[key].(type) {
	case []string:
		return value
	case []any:
		result := make([]string, 0, len(value))
		for _, item := range value {
			result = append(result, toText(item))
		}
		return result
	case nil:
		return nil
	default:
		if text := toText(value); text != "" {
			return []string{text}
		}
	}

	return nil
}

// All 返回全部输入。
func (q *Request) All() map[string]any { return q.input() }

// Query 读取查询串字段，缺失时返回默认值。
func (q *Request) Query(key string, defaultValue ...string) string {
	if value := q.r.URL.Query().Get(key); value != "" {
		return value
	}
	if len(defaultValue) > 0 {
		return defaultValue[0]
	}

	return ""
}

// Queries 返回展平后的查询串（同名多值取第一个）。
func (q *Request) Queries() map[string]string {
	values := q.r.URL.Query()
	result := make(map[string]string, len(values))
	for key := range values {
		result[key] = values.Get(key)
	}

	return result
}

// QueryInt 读取整数查询参数，缺失或无法解析时返回默认值。
func (q *Request) QueryInt(key string, defaultValue ...int) int {
	fallback := 0
	if len(defaultValue) > 0 {
		fallback = defaultValue[0]
	}
	raw := q.r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}

	return toInt(raw)
}

// Route 读取路由参数。
func (q *Request) Route(key string) string { return q.r.PathValue(key) }

// RouteInt 读取整数路由参数。
func (q *Request) RouteInt(key string) int { return toInt(q.r.PathValue(key)) }

// Session 返回会话包装；没有会话中间件时返回 nil（与原实现一致）。
func (q *Request) Session() *Session {
	store := q.r.Session()
	if store == nil {
		return nil
	}

	return &Session{s: store}
}

// Path 返回请求路径。
func (q *Request) Path() string { return q.r.URL.Path }

// Method 返回 HTTP 方法。
func (q *Request) Method() string { return q.r.Method }

// Ip 返回客户端 IP。
func (q *Request) Ip() string { return q.r.IP() }

// Host 返回请求 Host（含端口）。
func (q *Request) Host() string { return q.r.Host }

// Header 读取请求头。
func (q *Request) Header(key string) string { return q.r.Header.Get(key) }

// Origin 返回底层标准请求，对应 Goravel 的 Origin()。
func (q *Request) Origin() *http.Request { return q.r.Request }

// Cookie 读取 cookie 值。
func (q *Request) Cookie(key string) string { return q.r.CookieValue(key) }

// File 读取上传文件。
func (q *Request) File(key string) (*File, error) {
	uploads := map[string]*web.Upload{}
	if err := q.r.BindInto(&uploads); err != nil {
		return nil, err
	}

	upload := uploads[key]
	if upload == nil {
		return nil, http.ErrMissingFile
	}

	return &File{upload: upload}, nil
}

// File 是上传文件的包装，提供控制器需要的本地临时路径。
type File struct {
	upload *web.Upload
}

// File 返回上传文件的临时路径（调用方负责清理）。
func (f *File) File() string { return f.upload.Path() }

// Name 返回客户端原始文件名。
func (f *File) Name() string { return f.upload.Name }

// Size 返回文件字节数。
func (f *File) Size() int64 { return f.upload.Size }

// GetClientOriginalExtension 返回原始扩展名（不含点）。
func (f *File) GetClientOriginalExtension() string {
	if index := strings.LastIndex(f.upload.Name, "."); index >= 0 {
		return f.upload.Name[index+1:]
	}

	return ""
}

// Session 是 Goravel 会话 API 的适配。
type Session struct {
	s interface {
		Get(key string) any
		Put(key string, value any)
		Forget(keys ...string)
		Flash(key string, value any)
		Regenerate()
		Invalidate()
		Token() string
	}
}

// Get 读取会话值。
func (s *Session) Get(key string) any { return s.s.Get(key) }

// GetString 读取字符串会话值。
func (s *Session) GetString(key, fallback string) string {
	if value := s.s.Get(key); value != nil {
		if text := toText(value); text != "" {
			return text
		}
	}

	return fallback
}

// Put 写入会话值。
func (s *Session) Put(key string, value any) { s.s.Put(key, value) }

// Pull 读取并删除会话值。
func (s *Session) Pull(key string) any {
	value := s.s.Get(key)
	s.s.Forget(key)

	return value
}

// Forget 删除会话值。
func (s *Session) Forget(keys ...string) { s.s.Forget(keys...) }

// Flash 写入一次性会话值。
func (s *Session) Flash(key string, value any) { s.s.Flash(key, value) }

// Regenerate 轮换会话 ID。
func (s *Session) Regenerate() { s.s.Regenerate() }

// Invalidate 清空并重建会话。
func (s *Session) Invalidate() { s.s.Invalidate() }

// Token 返回 CSRF token。
func (s *Session) Token() string { return s.s.Token() }

// CurrentUID 转发到 internal/auth，便于控制器少一层导入。
func (c Context) CurrentUID() int { return auth.CurrentUID(c.req.r) }
