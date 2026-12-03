// Package console 提供应用的 CLI 命令。
package console

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"neoskin/internal/db"
	"neoskin/internal/runtime"
)

// InstallCommand 对应 PHP 安装向导里的建表步骤（幂等）。
//
// 用途：CI、容器启动、本地开发时不必手动走一遍 /setup 页面。
// 已存在的表不会被改动，因此可以安全地重复执行。
type InstallCommand struct{}

// Name 返回命令名。
func (InstallCommand) Name() string { return "neoskin:install" }

// Description 返回命令说明。
func (InstallCommand) Description() string {
	return "创建 NeoSkin 的数据库表（幂等，可重复执行）"
}

// Run 执行建表。
func (InstallCommand) Run(ctx context.Context, c *console.Console) error {
	conn, dialect, err := runtime.Connection()
	if err != nil {
		return fmt.Errorf("连接数据库失败：%w", err)
	}
	defer conn.Close()

	created, err := db.NewInstaller(conn, dialect).Install(ctx)
	if err != nil {
		return fmt.Errorf("建表失败：%w", err)
	}

	c.Successf("数据库就绪（方言 %s，新建 %d 张表）", dialect.Name, created)

	return nil
}

var _ laravel.Command = InstallCommand{}
