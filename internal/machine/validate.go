package machine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func Validate(basePath string) []error {
	var errs []error

	governorPath := filepath.Join(basePath, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor")
	governor, err := readTrimmed(governorPath)
	if err != nil {
		errs = append(errs, fmt.Errorf("reading CPU governor: %w", err))
	} else if governor != "performance" {
		errs = append(errs, fmt.Errorf("CPU governor is %q, want \"performance\"", governor))
	}

	amdBoostPath := filepath.Join(basePath, "sys/devices/system/cpu/cpufreq/boost")
	intelTurboPath := filepath.Join(basePath, "sys/devices/system/cpu/intel_pstate/no_turbo")

	if val, err := readTrimmed(amdBoostPath); err == nil {
		if val != "0" {
			errs = append(errs, fmt.Errorf("AMD turbo boost is enabled (boost = %q, want \"0\")", val))
		}
	} else if val, err := readTrimmed(intelTurboPath); err == nil {
		if val != "1" {
			errs = append(errs, fmt.Errorf("Intel turbo is not disabled (no_turbo = %q, want \"1\")", val))
		}
	}

	aslrPath := filepath.Join(basePath, "proc/sys/kernel/randomize_va_space")
	aslr, err := readTrimmed(aslrPath)
	if err != nil {
		errs = append(errs, fmt.Errorf("reading ASLR setting: %w", err))
	} else if aslr != "0" {
		errs = append(errs, fmt.Errorf("ASLR is enabled (randomize_va_space = %q, want \"0\")", aslr))
	}

	return errs
}

func ValidateErr(basePath string) error {
	errs := Validate(basePath)
	if len(errs) == 0 {
		return nil
	}
	return errors.Join(errs...)
}

func readTrimmed(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}
