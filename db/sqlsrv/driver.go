// Package sqlsrv 是 Laravel for Go 的 SQL Server 驱动占位实现。
//
// 上游 laravel-go（go.laravel.com）的 db.Dialect 目前只有 Postgres / MySQL /
// MariaDB / SQLite 四种方言，没有 SQL Server，因此无法真正打开 MSSQL 连接。
//
// 本包仍然实现完整的 db.Driver 接口并把 sqlsrv / sqlserver / mssql 三个 scheme
// 注册进应用，目的是让占位现在就位：
//
//   - 运维在 .env 里写 sqlsrv://… 时，启动阶段得到的是「MSSQL 暂不支持」这句
//     明确的中文错误，而不是「no driver registered for scheme sqlsrv」这种
//     看起来像配置写错的提示；
//   - 上游补齐 db.SQLServer 方言后，只需把 Open 换成真实实现（连接串解析可
//     直接复用 internal/db 里已验证的 go-mssqldb 逻辑），调用方零改动。
//
// 与此同时 NeoSkin 的业务数据层（internal/db + internal/repo）自带完整的
// sqlsrv 方言支持，可在框架能力就绪后平滑接回。
package sqlsrv

import (
	"database/sql"
	"errors"

	laraveldb "go.laravel.com/db"
)

// ErrUnsupported 表示当前框架版本还不具备 SQL Server 方言。
var ErrUnsupported = errors.New(
	"MSSQL (sqlsrv) 暂不支持：laravel-go 的 db.Dialect 尚未提供 SQL Server 方言。" +
		"请改用 mysql / mariadb / postgres / sqlite，或等待上游补齐后启用本驱动",
)

// Driver 是 MSSQL 的占位 db.Driver 实现。
var Driver laraveldb.Driver = driver{}

type driver struct{}

// Schemes 覆盖 SQL Server 常见的三种写法。
func (driver) Schemes() []string {
	return []string{"sqlsrv", "sqlserver", "mssql"}
}

// Open 目前总是返回 ErrUnsupported。
func (driver) Open(laraveldb.Config) (*sql.DB, laraveldb.Dialect, error) {
	return nil, 0, ErrUnsupported
}

// Failure 在驱动不可用时不参与错误分类。
func (driver) Failure(error) laraveldb.Failure {
	return laraveldb.OtherFailure
}

// Code 在驱动不可用时不返回数据库错误码。
func (driver) Code(error) string {
	return ""
}
