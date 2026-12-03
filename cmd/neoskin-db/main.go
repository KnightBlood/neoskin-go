// Command neoskin-db 是本地/CI 用的数据库工具：
//
//	go run ./cmd/neoskin-db install    # 建表（幂等）
//	go run ./cmd/neoskin-db seed       # 建表并写入一个管理员账号
//
// 生产环境的建表与初始管理员仍走 /setup 安装向导；这个命令只用于开发、
// 集成测试和 CI，避免每次手工点一遍安装页。
package main

import (
	"context"
	"fmt"
	"os"

	"neoskin/internal/db"
	"neoskin/internal/model"
	"neoskin/internal/php"
	"neoskin/internal/repo"
	"neoskin/internal/runtime"
)

func main() {
	action := "install"
	if len(os.Args) > 1 {
		action = os.Args[1]
	}

	conn, dialect, err := runtime.Connection()
	if err != nil {
		fail("open database: %v", err)
	}
	defer conn.Close()

	installer := db.NewInstaller(conn, dialect)
	created, err := installer.Install(context.Background())
	if err != nil {
		fail("install schema: %v", err)
	}
	fmt.Printf("schema ready (%d tables created, dialect=%s)\n", created, dialect.Name)

	if action != "seed" {
		return
	}

	users := repo.NewUserRepository(conn, dialect)
	players := repo.NewPlayerRepository(conn, dialect)

	const email = "admin@neoskin.local"
	if count, err := users.CountByEmail(email); err == nil && count > 0 {
		fmt.Println("seed: admin already exists")
		return
	}

	hashed, err := php.HashPassword("password", 0)
	if err != nil {
		fail("hash password: %v", err)
	}

	uid, err := users.Insert(email, "NeoSkin", hashed, "127.0.0.1", 1000)
	if err != nil {
		fail("insert admin: %v", err)
	}
	if _, err := conn.Exec("UPDATE users SET permission = ? WHERE uid = ?", model.PermissionSuper, uid); err != nil {
		fail("grant admin: %v", err)
	}
	if _, err := players.InsertWithSkin(uid, "NeoSkin", 0); err != nil {
		fail("insert player: %v", err)
	}

	fmt.Printf("seed: admin uid=%d email=%s password=password\n", uid, email)
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "neoskin-db: "+format+"\n", args...)
	os.Exit(1)
}
