package machine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSysFile(t *testing.T, base, relPath, content string) {
	t.Helper()
	full := filepath.Join(base, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setupValidSysfs(t *testing.T, base string) {
	t.Helper()
	writeSysFile(t, base, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", "performance\n")
	writeSysFile(t, base, "sys/devices/system/cpu/cpufreq/boost", "0\n")
	writeSysFile(t, base, "proc/sys/kernel/randomize_va_space", "0\n")
}

func TestValidateAllValid(t *testing.T) {
	base := t.TempDir()
	setupValidSysfs(t, base)

	errs := Validate(base)
	if len(errs) != 0 {
		t.Errorf("Validate() returned %d errors, want 0:", len(errs))
		for _, err := range errs {
			t.Errorf("  %v", err)
		}
	}
}

func TestValidateGovernorNotPerformance(t *testing.T) {
	base := t.TempDir()
	setupValidSysfs(t, base)
	writeSysFile(t, base, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", "powersave\n")

	errs := Validate(base)
	if len(errs) == 0 {
		t.Fatal("Validate() returned no errors, want governor error")
	}

	found := false
	for _, err := range errs {
		if strings.Contains(err.Error(), "governor") && strings.Contains(err.Error(), "powersave") {
			found = true
		}
	}
	if !found {
		t.Error("expected governor error mentioning 'powersave'")
	}
}

func TestValidateAMDBoostEnabled(t *testing.T) {
	base := t.TempDir()
	setupValidSysfs(t, base)
	writeSysFile(t, base, "sys/devices/system/cpu/cpufreq/boost", "1\n")

	errs := Validate(base)
	if len(errs) == 0 {
		t.Fatal("Validate() returned no errors, want boost error")
	}

	found := false
	for _, err := range errs {
		if strings.Contains(err.Error(), "boost") || strings.Contains(err.Error(), "turbo") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected turbo/boost error, got: %v", errs)
	}
}

func TestValidateIntelTurboNotDisabled(t *testing.T) {
	base := t.TempDir()
	writeSysFile(t, base, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", "performance\n")
	writeSysFile(t, base, "sys/devices/system/cpu/intel_pstate/no_turbo", "0\n")
	writeSysFile(t, base, "proc/sys/kernel/randomize_va_space", "0\n")

	errs := Validate(base)
	if len(errs) == 0 {
		t.Fatal("Validate() returned no errors, want Intel turbo error")
	}

	found := false
	for _, err := range errs {
		if strings.Contains(err.Error(), "turbo") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected turbo error, got: %v", errs)
	}
}

func TestValidateASLREnabled(t *testing.T) {
	base := t.TempDir()
	setupValidSysfs(t, base)
	writeSysFile(t, base, "proc/sys/kernel/randomize_va_space", "2\n")

	errs := Validate(base)
	if len(errs) == 0 {
		t.Fatal("Validate() returned no errors, want ASLR error")
	}

	found := false
	for _, err := range errs {
		if strings.Contains(err.Error(), "ASLR") || strings.Contains(err.Error(), "randomize_va_space") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected ASLR error, got: %v", errs)
	}
}

func TestValidateMultipleFailures(t *testing.T) {
	base := t.TempDir()
	writeSysFile(t, base, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", "powersave\n")
	writeSysFile(t, base, "sys/devices/system/cpu/cpufreq/boost", "1\n")
	writeSysFile(t, base, "proc/sys/kernel/randomize_va_space", "2\n")

	errs := Validate(base)
	if len(errs) < 3 {
		t.Errorf("Validate() returned %d errors, want at least 3:", len(errs))
		for _, err := range errs {
			t.Errorf("  %v", err)
		}
	}
}

func TestValidateMissingGovernorFile(t *testing.T) {
	base := t.TempDir()
	writeSysFile(t, base, "sys/devices/system/cpu/cpufreq/boost", "0\n")
	writeSysFile(t, base, "proc/sys/kernel/randomize_va_space", "0\n")

	errs := Validate(base)
	if len(errs) == 0 {
		t.Fatal("Validate() returned no errors, want governor file missing error")
	}

	found := false
	for _, err := range errs {
		if strings.Contains(err.Error(), "governor") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected governor error, got: %v", errs)
	}
}

func TestValidateNoTurboControl(t *testing.T) {
	base := t.TempDir()
	writeSysFile(t, base, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", "performance\n")
	writeSysFile(t, base, "proc/sys/kernel/randomize_va_space", "0\n")

	errs := Validate(base)
	if len(errs) == 0 {
		t.Fatal("Validate() returned no errors, want turbo control error")
	}
	found := false
	for _, err := range errs {
		if strings.Contains(err.Error(), "turbo") || strings.Contains(err.Error(), "boost") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected turbo/boost validation error, got: %v", errs)
	}
}

func TestValidateChecksAllCPUCores(t *testing.T) {
	base := t.TempDir()
	writeSysFile(t, base, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", "performance\n")
	writeSysFile(t, base, "sys/devices/system/cpu/cpu1/cpufreq/scaling_governor", "powersave\n")
	writeSysFile(t, base, "sys/devices/system/cpu/cpufreq/boost", "0\n")
	writeSysFile(t, base, "proc/sys/kernel/randomize_va_space", "0\n")

	errs := Validate(base)
	if len(errs) == 0 {
		t.Fatal("Validate() returned no errors, want per-core governor mismatch")
	}
	found := false
	for _, err := range errs {
		if strings.Contains(err.Error(), "cpu1") && strings.Contains(err.Error(), "powersave") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected cpu1 governor mismatch error, got: %v", errs)
	}
}

func TestValidateMissingASLRFile(t *testing.T) {
	base := t.TempDir()
	writeSysFile(t, base, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", "performance\n")
	writeSysFile(t, base, "sys/devices/system/cpu/cpufreq/boost", "0\n")

	errs := Validate(base)
	if len(errs) == 0 {
		t.Fatal("Validate() returned no errors, want ASLR file missing error")
	}

	found := false
	for _, err := range errs {
		if strings.Contains(err.Error(), "ASLR") || strings.Contains(err.Error(), "randomize_va_space") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected ASLR error, got: %v", errs)
	}
}

func TestCurrentSettings(t *testing.T) {
	base := t.TempDir()
	writeSysFile(t, base, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", "performance\n")
	writeSysFile(t, base, "sys/devices/system/cpu/cpu1/cpufreq/scaling_governor", "performance\n")
	writeSysFile(t, base, "sys/devices/system/cpu/cpufreq/boost", "1\n")
	writeSysFile(t, base, "proc/sys/kernel/randomize_va_space", "2\n")

	settings, err := CurrentSettings(base)
	if err != nil {
		t.Fatalf("CurrentSettings() error = %v", err)
	}
	if settings.CPUGovernor != "performance" {
		t.Errorf("CPUGovernor = %q, want %q", settings.CPUGovernor, "performance")
	}
	if !settings.TurboBoost {
		t.Error("TurboBoost = false, want true")
	}
	if !settings.ASLR {
		t.Error("ASLR = false, want true")
	}
}
