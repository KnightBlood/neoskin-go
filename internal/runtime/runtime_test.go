package runtime

import (
	"os"
	"testing"
)

// StorageRoot 优先读环境变量，其次读 .env，最后回落到 storage。
func TestStorageRootFromEnv(t *testing.T) {
	Reset()
	t.Cleanup(Reset)

	t.Setenv("NEOSKIN_STORAGE_ROOT", "/tmp/neoskin-storage")

	if got := StorageRoot(); got != "/tmp/neoskin-storage" {
		t.Fatalf("StorageRoot() = %q, want /tmp/neoskin-storage", got)
	}
}

// 没有配置时使用默认目录。
func TestStorageRootDefault(t *testing.T) {
	previous, existed := os.LookupEnv("NEOSKIN_STORAGE_ROOT")
	_ = os.Unsetenv("NEOSKIN_STORAGE_ROOT")
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv("NEOSKIN_STORAGE_ROOT", previous)
		}
	})
	Reset()
	t.Cleanup(Reset)

	if got := StorageRoot(); got != "storage" {
		t.Fatalf("StorageRoot() = %q, want storage", got)
	}
}
