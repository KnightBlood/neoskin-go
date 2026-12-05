package service

import (
	"testing"

	"neoskin/internal/dbtest"
)

// TestOptionService 验证默认值、写入、以及新实例从库里重新读取。
func TestOptionService(t *testing.T) {
	ctx := dbtest.Open(t)

	options := NewOption(ctx)
	if got := options.Int("user_initial_score", 0); got != 1000 {
		t.Fatalf("default score=%d", got)
	}
	if !options.Bool("register_with_player_name", false) {
		t.Fatal("default register_with_player_name should be true")
	}

	if err := options.Set("user_initial_score", "42"); err != nil {
		t.Fatal(err)
	}
	if got := options.Int("user_initial_score", 0); got != 42 {
		t.Fatalf("updated score=%d", got)
	}

	if err := options.Set("user_initial_score", "7"); err != nil {
		t.Fatal(err)
	}
	fresh := NewOption(ctx)
	if got := fresh.Int("user_initial_score", 0); got != 7 {
		t.Fatalf("persisted score=%d", got)
	}
}
