// Package console 提供应用的 CLI 命令。
package console

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"neoskin/database/migrations"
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

// Run 执行建表：走框架的 migrate 机制，schema builder 生成各方言 DDL。
func (InstallCommand) Run(ctx context.Context, c *console.Console) error {
	conn := db.From(ctx)

	ran, err := db.Migrator{DB: conn, Migrations: migrations.All}.Migrate(ctx)
	if err != nil {
		return fmt.Errorf("建表失败：%w", err)
	}

	c.Successf("数据库就绪（方言 %s，执行 %d 个迁移）", conn.Dialect(), ran)

	return nil
}

var _ laravel.Command = InstallCommand{}
