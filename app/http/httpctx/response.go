package httpctx

import (
	"net/http"

	"go.laravel.com/web"
)

// Response 复刻 Goravel 的响应构造器：每个方法都立即返回 laravel-go 的
// *web.Response，调用方可以继续链式修改，也可以直接 return。
type Response struct {
	req *Request
}

// Json 是 Goravel 的 JSON 对象简写：http.Json{"code": 0}。
type Json map[string]any

// String 返回纯文本响应。
func (p *Response) String(status int, body string) *web.Response {
	return web.Text(body).WithStatus(status)
}

// Json 返回 JSON 响应。
func (p *Response) Json(status int, value any) *web.Response {
	return web.JSON(value).WithStatus(status)
}

// Data 返回指定 Content-Type 的原始响应。
func (p *Response) Data(status int, contentType string, body []byte) *web.Response {
	return web.Text(string(body)).WithStatus(status).WithHeader("Content-Type", contentType)
}

// Redirect 返回重定向响应。
func (p *Response) Redirect(status int, location string) *web.Response {
	return web.Redirect(location).WithStatus(status)
}

// Header 设置响应头（Goravel 在这里是就地修改，这里改为写在返回的响应上）。
//
// 原实现依赖可变响应对象，而 laravel-go 的响应是不可变链式结构，因此
// 这里返回响应，调用方必须使用返回值。
func (p *Response) Header(key, value string) *web.Response {
	return web.Text("").WithHeader(key, value)
}

// Cookie 附加 cookie。
func (p *Response) Cookie(cookie Cookie) *web.Response {
	c := cookie

	return web.Text("").WithCookie(&c)
}

// File 返回文件下载响应。
func (p *Response) File(path string) *web.Response {
	return web.File(path)
}

// Abort 返回一个状态码响应（替代 Goravel 的 panic/abort 语义）。
func (p *Response) Abort(status int) *web.Response {
	return web.Text(http.StatusText(status)).WithStatus(status)
}
