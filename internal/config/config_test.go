package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "runner.toml"), []byte(`
[machine]
id = "test-machine"
`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Machine.ID != "test-machine" {
		t.Errorf("got machine ID %q, want %q", cfg.Machine.ID, "test-machine")
	}
}

func TestLoadMissingID(t *testing.T) {
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "runner.toml"), []byte(`
[machine]
`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Load(dir)
	if err == nil {
		t.Fatal("expected error for missing machine ID")
	}
}

func TestLoadMissingFile(t *testing.T) {
	dir := t.TempDir()
	_, err := Load(dir)
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}
