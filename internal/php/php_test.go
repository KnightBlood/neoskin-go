package php

import (
	"testing"

	laravelhash "go.laravel.com/hash"
)

// 哈希本身由框架提供，这里只守住「与 PHP 的 password_hash/password_verify
// 互认」这条约束：$2y$ 前缀能校验、生成的哈希也是 $2y$。
func TestFrameworkHashStaysPhpCompatible(t *testing.T) {
	const hashed = "$2y$12$et7QWmQ/rUtcXmSygxSRLOvFW9wdPNwZqX0Au8if0NCHdbtq3sUPC"

	if !laravelhash.Check("test", hashed) {
		t.Fatal("expected $2y$ hash to verify")
	}
	if laravelhash.Check("wrong", hashed) {
		t.Fatal("wrong password must not verify")
	}

	generated, err := laravelhash.Hasher{Rounds: 4}.Make("secret123")
	if err != nil {
		t.Fatal(err)
	}
	if len(generated) != 60 || generated[0:4] != "$2y$" {
		t.Fatalf("unexpected hash: %q", generated)
	}
	if !laravelhash.Check("secret123", generated) {
		t.Fatal("generated hash must verify")
	}
}

func TestSha256Hex(t *testing.T) {
	if got := Sha256Hex([]byte("abc")); got !=
		"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("sha256=%s", got)
	}
}
