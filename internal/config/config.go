package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Machine MachineConfig `toml:"machine"`
}

type MachineConfig struct {
	ID string `toml:"id"`
}

var machineIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func FindRepoRoot(startDir string) (string, error) {
	dir := startDir
	for {
		gitPath := filepath.Join(dir, ".git")
		if _, err := os.Stat(gitPath); err == nil {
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
	if err := ValidateMachineID(cfg.Machine.ID); err != nil {
		return nil, fmt.Errorf("%s: invalid machine.id %q: %w", path, cfg.Machine.ID, err)
	}
	return &cfg, nil
}

func ValidateMachineID(id string) error {
	if id == "" {
		return fmt.Errorf("value is empty")
	}
	if strings.ContainsAny(id, `/\`) {
		return fmt.Errorf("must not contain path separators")
	}
	if id == "." || id == ".." || strings.Contains(id, "..") {
		return fmt.Errorf("must not contain dot path segments")
	}
	if !machineIDPattern.MatchString(id) {
		return fmt.Errorf("must match %s", machineIDPattern.String())
	}
	return nil
}
