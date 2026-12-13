package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsurePresentEmptyFillsAbsentKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("MINING_POOL_ADDRESS=\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsurePresentEmpty(path, []string{"POSTGRES_PASSWORD"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	want := "MINING_POOL_ADDRESS=\nPOSTGRES_PASSWORD=\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEnsurePresentEmptyNeverClobbersExistingValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	original := "MINING_POOL_ADDRESS=\nPOSTGRES_PASSWORD=realsecret123\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsurePresentEmpty(path, []string{"POSTGRES_PASSWORD"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != original {
		t.Fatalf("file was modified: got %q, want unchanged %q", string(b), original)
	}
}
