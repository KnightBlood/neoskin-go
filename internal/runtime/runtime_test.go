package runtime

import (
	"os"
	"testing"
)

func TestConnectionFromURL(t *testing.T) {
	cases := map[string]string{
		"sqlite:/tmp/e2e.sqlite":                         "sqlite",
		"sqlite3::memory:":                               "sqlite",
		"mysql://user:pass@127.0.0.1:3306/blessing_skin": "mysql",
		"mariadb://user:pass@127.0.0.1:3306/db":          "mariadb",
		"postgres://user:pass@127.0.0.1:5432/db":         "pgsql",
		"pgsql://user:pass@127.0.0.1:5432/db":            "pgsql",
		"sqlsrv://user:pass@127.0.0.1:1433/db":           "sqlsrv",
		"":                                               "",
		"nonsense":                                       "",
		"redis://127.0.0.1:6379":                         "",
	}

	for url, want := range cases {
		if got := connectionFromURL(url); got != want {
			t.Errorf("connectionFromURL(%q) = %q, want %q", url, got, want)
		}
	}
}

// bootstrap 在合成 `DATABASE_URL` 后会删掉 `DB_CONNECTION`，这里验证运行时能还原。
func TestEnvRestoresDBConnection(t *testing.T) {
	previous, existed := os.LookupEnv("DB_CONNECTION")
	_ = os.Unsetenv("DB_CONNECTION")
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv("DB_CONNECTION", previous)
			return
		}
		_ = os.Unsetenv("DB_CONNECTION")
	})

	t.Setenv("DATABASE_URL", "sqlite:/tmp/neoskin-e2e.sqlite")

	if got := env("DB_CONNECTION"); got != "sqlite" {
		t.Fatalf("env(DB_CONNECTION) = %q, want sqlite", got)
	}
}

// 没有 DATABASE_URL 时也不该凭空造出驱动名。
func TestEnvWithoutURLIsEmpty(t *testing.T) {
	previous, existed := os.LookupEnv("DB_CONNECTION")
	_ = os.Unsetenv("DB_CONNECTION")
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv("DB_CONNECTION", previous)
			return
		}
		_ = os.Unsetenv("DB_CONNECTION")
	})

	t.Setenv("DATABASE_URL", "")

	if got := env("DB_CONNECTION"); got != "" {
		t.Fatalf("env(DB_CONNECTION) = %q, want empty", got)
	}
}
