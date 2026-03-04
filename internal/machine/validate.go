package machine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Settings struct {
	CPUGovernor string
	TurboBoost  bool
	ASLR        bool
}

type governorState struct {
	CPU   string
	Value string
}

func Validate(basePath string) []error {
	var errs []error

	governors, governorErrs := readGovernors(basePath)
	errs = append(errs, governorErrs...)
	for _, governor := range governors {
		if governor.Value != "performance" {
			errs = append(errs, fmt.Errorf("CPU governor for %s is %q, want \"performance\"", governor.CPU, governor.Value))
		}
	}

	turboEnabled, err := readTurboBoost(basePath)
	if err != nil {
		errs = append(errs, err)
	} else if turboEnabled {
		errs = append(errs, fmt.Errorf("turbo boost is enabled, want disabled"))
	}

	aslrEnabled, err := readASLR(basePath)
	if err != nil {
		errs = append(errs, err)
	} else if aslrEnabled {
		errs = append(errs, fmt.Errorf("ASLR is enabled (randomize_va_space != \"0\"), want disabled"))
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

func CurrentSettings(basePath string) (*Settings, error) {
	governors, governorErrs := readGovernors(basePath)
	if len(governorErrs) > 0 {
		return nil, errors.Join(governorErrs...)
	}

	turboEnabled, err := readTurboBoost(basePath)
	if err != nil {
		return nil, err
	}

	aslrEnabled, err := readASLR(basePath)
	if err != nil {
		return nil, err
	}

	return &Settings{
		CPUGovernor: summarizeGovernors(governors),
		TurboBoost:  turboEnabled,
		ASLR:        aslrEnabled,
	}, nil
}

func readGovernors(basePath string) ([]governorState, []error) {
	pattern := filepath.Join(basePath, "sys/devices/system/cpu/cpu[0-9]*/cpufreq/scaling_governor")
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, []error{fmt.Errorf("finding CPU governor files: %w", err)}
	}
	if len(paths) == 0 {
		return nil, []error{fmt.Errorf("no CPU governor files found at %s", pattern)}
	}

	sort.Strings(paths)
	states := make([]governorState, 0, len(paths))
	var errs []error
	for _, path := range paths {
		value, err := readTrimmed(path)
		cpu := filepath.Base(filepath.Dir(filepath.Dir(path)))
		if err != nil {
			errs = append(errs, fmt.Errorf("reading CPU governor for %s: %w", cpu, err))
			continue
		}
		states = append(states, governorState{CPU: cpu, Value: value})
	}
	return states, errs
}

func summarizeGovernors(governors []governorState) string {
	if len(governors) == 0 {
		return ""
	}
	values := make(map[string]struct{}, len(governors))
	for _, governor := range governors {
		values[governor.Value] = struct{}{}
	}
	if len(values) == 1 {
		for value := range values {
			return value
		}
	}
	unique := make([]string, 0, len(values))
	for value := range values {
		unique = append(unique, value)
	}
	sort.Strings(unique)
	return "mixed(" + strings.Join(unique, ",") + ")"
}

func readTurboBoost(basePath string) (bool, error) {
	amdBoostPath := filepath.Join(basePath, "sys/devices/system/cpu/cpufreq/boost")
	if _, err := os.Stat(amdBoostPath); err == nil {
		val, err := readTrimmed(amdBoostPath)
		if err != nil {
			return false, fmt.Errorf("reading AMD turbo boost setting: %w", err)
		}
		switch val {
		case "0":
			return false, nil
		case "1":
			return true, nil
		default:
			return false, fmt.Errorf("reading AMD turbo boost setting: unexpected value %q", val)
		}
	} else if !os.IsNotExist(err) {
		return false, fmt.Errorf("checking AMD turbo boost setting: %w", err)
	}

	intelTurboPath := filepath.Join(basePath, "sys/devices/system/cpu/intel_pstate/no_turbo")
	if _, err := os.Stat(intelTurboPath); err == nil {
		val, err := readTrimmed(intelTurboPath)
		if err != nil {
			return false, fmt.Errorf("reading Intel turbo setting: %w", err)
		}
		switch val {
		case "0":
			return true, nil
		case "1":
			return false, nil
		default:
			return false, fmt.Errorf("reading Intel turbo setting: unexpected value %q", val)
		}
	} else if !os.IsNotExist(err) {
		return false, fmt.Errorf("checking Intel turbo setting: %w", err)
	}

	return false, fmt.Errorf("no turbo boost control file found (checked AMD and Intel paths)")
}

func readASLR(basePath string) (bool, error) {
	aslrPath := filepath.Join(basePath, "proc/sys/kernel/randomize_va_space")
	aslr, err := readTrimmed(aslrPath)
	if err != nil {
		return false, fmt.Errorf("reading ASLR setting: %w", err)
	}
	switch aslr {
	case "0":
		return false, nil
	case "1", "2":
		return true, nil
	default:
		return false, fmt.Errorf("reading ASLR setting: unexpected value %q", aslr)
	}
}

func readTrimmed(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}
