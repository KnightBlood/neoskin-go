// Package migrations 是 NeoSkin 的数据库迁移（laravel-go 的 migrate 机制）。
//
// 建表语句全部由框架的 schema builder 生成，不再手写各方言 DDL；
// 列名、类型、默认值、索引与 PHP `blessing-skin-server` 的迁移结果逐列对齐。
// 在已由 PHP/旧版本建好表的库上运行时，每个迁移先检查表是否存在，存在则跳过，
// 因此可以直接接管存量数据库。
package migrations

import "go.laravel.com/db"

// All 是按名称顺序执行的迁移清单。
var All = []db.Migration{
	{Name: "2026_12_04_000001_create_core_tables", Run: createCoreTables},
}
