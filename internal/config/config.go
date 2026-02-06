package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Machine MachineConfig `toml:"machine"`
}

type MachineConfig struct {
	ID string `toml:"id"`
}

func FindRepoRoot(startDir string) (string, error) {
	dir := startDir
	for {
		gitPath := filepath.Join(dir, ".git")
		if info, err := os.Stat(gitPath); err == nil && info.IsDir() {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no .git directory found above %s", startDir)
		}
		dir = parent
	}
}

func Load(repoRoot string) (*Config, error) {
	path := filepath.Join(repoRoot, "runner.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	if cfg.Machine.ID == "" {
		return nil, fmt.Errorf("%s: machine.id is required", path)
	}
	return &cfg, nil
}
