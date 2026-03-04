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

func TestLoadInvalidID(t *testing.T) {
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "runner.toml"), []byte(`
[machine]
id = "../escape"
`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Load(dir)
	if err == nil {
		t.Fatal("expected error for invalid machine ID")
	}
}

func TestLoadMissingFile(t *testing.T) {
	dir := t.TempDir()
	_, err := Load(dir)
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestFindRepoRootWithGitFile(t *testing.T) {
	root := t.TempDir()
	gitFile := filepath.Join(root, ".git")
	if err := os.WriteFile(gitFile, []byte("gitdir: /tmp/fake-git-dir\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := FindRepoRoot(sub)
	if err != nil {
		t.Fatalf("FindRepoRoot() error = %v", err)
	}
	if got != root {
		t.Fatalf("FindRepoRoot() = %q, want %q", got, root)
	}
}

func TestValidateMachineID(t *testing.T) {
	valid := []string{
		"ryzen-9950x",
		"bench01",
		"a_b.c-d",
		"A1",
	}
	for _, id := range valid {
		if err := ValidateMachineID(id); err != nil {
			t.Fatalf("ValidateMachineID(%q) unexpected error: %v", id, err)
		}
	}

	invalid := []string{
		"",
		".",
		"..",
		"../escape",
		"foo/../bar",
		"foo\\bar",
		" space",
		"-starts-with-dash",
	}
	for _, id := range invalid {
		if err := ValidateMachineID(id); err == nil {
			t.Fatalf("ValidateMachineID(%q) expected error", id)
		}
	}
}
