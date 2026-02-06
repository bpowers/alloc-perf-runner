#!/bin/bash
set -euo pipefail

# Configure the host for low-noise benchmark measurements.
# Requires specific sudoers entries (see CLAUDE.md) -- does NOT
# require general root access.
#
# Settings persist until reboot. This script is idempotent.

err=0

# Set CPU governor to performance on all cores.
# Prevents dynamic frequency scaling from introducing variance.
echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor >/dev/null || {
    echo "FAIL: could not set CPU governor to performance" >&2
    err=1
}

# Disable AMD precision boost (turbo).
# Turbo frequencies are thermally dependent and cause measurements to
# drift as the CPU heats up.
if [ -f /sys/devices/system/cpu/cpufreq/boost ]; then
    echo 0 | sudo tee /sys/devices/system/cpu/cpufreq/boost >/dev/null || {
        echo "FAIL: could not disable AMD boost" >&2
        err=1
    }
elif [ -f /sys/devices/system/cpu/intel_pstate/no_turbo ]; then
    echo 1 | sudo tee /sys/devices/system/cpu/intel_pstate/no_turbo >/dev/null || {
        echo "FAIL: could not disable Intel turbo" >&2
        err=1
    }
else
    echo "WARN: no turbo boost control found (neither AMD boost nor Intel pstate)" >&2
fi

# Disable ASLR.
# Address space layout randomization changes memory layout between runs,
# affecting cache behavior and introducing noise.
echo 0 | sudo tee /proc/sys/kernel/randomize_va_space >/dev/null || {
    echo "FAIL: could not disable ASLR" >&2
    err=1
}

# Validate all settings.
echo "--- machine setup status ---"

gov=$(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor)
if [ "$gov" = "performance" ]; then
    echo "CPU governor:  performance  [ok]"
else
    echo "CPU governor:  $gov  [UNEXPECTED]"
    err=1
fi

if [ -f /sys/devices/system/cpu/cpufreq/boost ]; then
    boost=$(cat /sys/devices/system/cpu/cpufreq/boost)
    if [ "$boost" = "0" ]; then
        echo "AMD boost:     disabled    [ok]"
    else
        echo "AMD boost:     enabled     [UNEXPECTED]"
        err=1
    fi
elif [ -f /sys/devices/system/cpu/intel_pstate/no_turbo ]; then
    no_turbo=$(cat /sys/devices/system/cpu/intel_pstate/no_turbo)
    if [ "$no_turbo" = "1" ]; then
        echo "Intel turbo:   disabled    [ok]"
    else
        echo "Intel turbo:   enabled     [UNEXPECTED]"
        err=1
    fi
fi

aslr=$(cat /proc/sys/kernel/randomize_va_space)
if [ "$aslr" = "0" ]; then
    echo "ASLR:          disabled    [ok]"
else
    echo "ASLR:          $aslr           [UNEXPECTED]"
    err=1
fi

if [ "$err" -ne 0 ]; then
    echo ""
    echo "Some settings could not be applied. See CLAUDE.md for required sudoers entries."
    exit 1
fi
