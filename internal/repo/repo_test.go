package repo

import (
	laravelhash "go.laravel.com/hash"
	"testing"

	"neoskin/internal/dbtest"
	"neoskin/internal/php"
)

// TestRepositoriesSQLite 在临时 SQLite 库上走完整链路：
// 框架迁移建表 → 仓储写入 → 关联查询 → 布尔/时间回读。
func TestRepositoriesSQLite(t *testing.T) {
	ctx := dbtest.Open(t)

	users := NewUserRepository(ctx)
	password, err := testPasswordHash("secret123")
	if err != nil {
		t.Fatal(err)
	}
	uid, err := users.Insert("user@example.com", "Steve", password, "127.0.0.1", 1000)
	if err != nil {
		t.Fatal(err)
	}

	user, err := users.FindByEmail("user@example.com")
	if err != nil || user == nil {
		t.Fatalf("find user: user=%v err=%v", user, err)
	}
	if user.UID != uid || !laravelhash.Check("secret123", user.Password) {
		t.Fatalf("unexpected user: %+v", user)
	}
	if user.RegisterAt == "" || user.LastSignAt == "" {
		t.Fatalf("时间列未回读: %+v", user)
	}

	players := NewPlayerRepository(ctx)
	pid, err := players.Insert(uid, "Steve")
	if err != nil {
		t.Fatal(err)
	}

	textures := NewTextureRepository(ctx)
	hash := php.Sha256Hex([]byte("texture"))
	tid, err := textures.Insert("Steve skin", "steve", hash, 1, uid, true, php.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := players.UpdateTextures(pid, tid, 0); err != nil {
		t.Fatal(err)
	}

	detail, err := players.FindDetailByName("Steve")
	if err != nil || detail == nil {
		t.Fatalf("find player: detail=%v err=%v", detail, err)
	}
	if detail.TidSkin != tid || detail.Permission != 0 {
		t.Fatalf("unexpected player: %+v", detail)
	}

	texture, err := textures.FindByTid(tid)
	if err != nil || texture == nil {
		t.Fatalf("find texture: texture=%v err=%v", texture, err)
	}
	if texture.Hash != hash || !texture.Public || texture.TextureModel() != "default" {
		t.Fatalf("unexpected texture: %+v", texture)
	}

	// 衣柜：无主键表走查询构造器。
	closet := NewClosetRepository(ctx)
	if err := closet.Add(uid, tid, "Steve skin"); err != nil {
		t.Fatal(err)
	}
	if exists, err := closet.InCloset(uid, tid); err != nil || !exists {
		t.Fatalf("in closet: %v %v", exists, err)
	}
	items, err := closet.AllForUser(uid)
	if err != nil || len(items) != 1 {
		t.Fatalf("closet items: %v %v", items, err)
	}
	if items[0].Texture.Public != true || items[0].ItemName != "Steve skin" {
		t.Fatalf("unexpected closet item: %+v", items[0])
	}
}

// testPasswordHash 用最低 cost 生成哈希：测试只关心能否校验通过，不关心强度。
func testPasswordHash(password string) (string, error) {
	return laravelhash.Hasher{Rounds: 4}.Make(password)
}
