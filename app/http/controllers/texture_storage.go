// 纹理文件读写的统一入口：走框架的文件系统（`storage` 盘，根目录见 bootstrap）。
//
// 原先这里是 `internal/storage` 自己拼路径、自己 os.WriteFile；现在只保留
// 「短 hash 校验 + 框架 Disk」两层，目录创建、写入原子性交给框架。

package controllers

import (
	"time"

	"go.laravel.com/storage"

	httpctx "neoskin/app/http/httpctx"
)

// textureDisk 是 bootstrap 里注册的 `textures` 盘（`<存储根>/textures`）。
// `storage.Use` 只记住盘名，每次调用时按传入的请求上下文解析。
var textureDisk = storage.Use("textures")

func textureExists(ctx httpctx.Context, hash string) bool {
	exists, err := textureDisk.Exists(ctx.Raw(), hash)
	return err == nil && exists
}

func textureRead(ctx httpctx.Context, hash string) ([]byte, error) {
	return textureDisk.Get(ctx.Raw(), hash)
}

func textureWrite(ctx httpctx.Context, hash string, data []byte) error {
	return textureDisk.Put(ctx.Raw(), hash, data)
}

func textureModified(ctx httpctx.Context, hash string) (time.Time, error) {
	return textureDisk.LastModified(ctx.Raw(), hash)
}

func textureDelete(ctx httpctx.Context, hash string) error {
	return textureDisk.Delete(ctx.Raw(), hash)
}
