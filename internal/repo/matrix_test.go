package repo

import (
	"fmt"
	laravelhash "go.laravel.com/hash"
	"testing"
	"time"

	"neoskin/internal/dbtest"
	"neoskin/internal/php"
)

// TestRepositoriesMatrix 在真实数据库上验证仓储层的方言差异（自增回填/时间戳/布尔）。
//
// CI 的 db-matrix 作业通过 DB_CONNECTION / DB_* 指定 mysql / mariadb / pgsql；
// 未配置真实库时自动跳过，本地只跑 TestRepositoriesSQLite。
func TestRepositoriesMatrix(t *testing.T) {
	ctx, dialect := dbtest.OpenFromEnv(t)

	users := NewUserRepository(ctx)
	password, err := testPasswordHash("secret123")
	if err != nil {
		t.Fatal(err)
	}
	email := fmt.Sprintf("repo-%d@matrix.local", time.Now().UnixNano())
	uid, err := users.Insert(email, "Matrix", password, "127.0.0.1", 1000)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	t.Cleanup(func() { _ = users.DeleteWithPlayers(uid) })

	user, err := users.FindByEmail(email)
	if err != nil || user == nil {
		t.Fatalf("find user: %v %v", user, err)
	}
	if !laravelhash.Check("secret123", user.Password) {
		t.Fatal("password verify failed")
	}
	if user.RegisterAt == "" || user.LastSignAt == "" {
		t.Fatalf("时间列未回读（dialect=%s）: %+v", dialect, user)
	}

	players := NewPlayerRepository(ctx)
	pid, err := players.Insert(uid, "MatrixPlayer")
	if err != nil {
		t.Fatalf("insert player: %v", err)
	}

	textures := NewTextureRepository(ctx)
	hash := php.Sha256Hex([]byte(email))
	tid, err := textures.Insert("Matrix skin", "alex", hash, 1, uid, true, php.Now())
	if err != nil {
		t.Fatalf("insert texture: %v", err)
	}
	t.Cleanup(func() { _ = textures.DeleteByTid(tid) })

	if err := players.UpdateTextures(pid, tid, 0); err != nil {
		t.Fatalf("update textures: %v", err)
	}

	detail, err := players.FindDetailByName("MatrixPlayer")
	if err != nil || detail == nil {
		t.Fatalf("find player: %v %v", detail, err)
	}
	if detail.TidSkin != tid || detail.Permission != 0 {
		t.Fatalf("unexpected player: %+v", detail)
	}
	if detail.LastModified == "" {
		t.Fatal("last_modified is empty")
	}

	texture, err := textures.FindByTid(tid)
	if err != nil || texture == nil {
		t.Fatalf("find texture: %v %v", texture, err)
	}
	if texture.TextureModel() != "slim" || !texture.Public || texture.UploadAt == "" {
		t.Fatalf("unexpected texture: %+v", texture)
	}
}
