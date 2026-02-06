package collect

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type TimingResult struct {
	ElapsedNS    int64
	RSSB         int64
	UserNS       int64
	SystemNS     int64
	PageFaults   int64
	PageReclaims int64
}

func ParseTimeOutput(line string) (*TimingResult, error) {
	fields := strings.Fields(line)
	if len(fields) != 6 {
		return nil, fmt.Errorf("parsing time output: expected 6 fields, got %d in %q", len(fields), line)
	}

	elapsed, err := parseSecondsToNS(fields[0])
	if err != nil {
		return nil, fmt.Errorf("parsing elapsed time %q: %w", fields[0], err)
	}

	rssKB, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("parsing RSS %q: %w", fields[1], err)
	}

	user, err := parseSecondsToNS(fields[2])
	if err != nil {
		return nil, fmt.Errorf("parsing user time %q: %w", fields[2], err)
	}

	system, err := parseSecondsToNS(fields[3])
	if err != nil {
		return nil, fmt.Errorf("parsing system time %q: %w", fields[3], err)
	}

	pageFaults, err := strconv.ParseInt(fields[4], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("parsing page faults %q: %w", fields[4], err)
	}

	pageReclaims, err := strconv.ParseInt(fields[5], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("parsing page reclaims %q: %w", fields[5], err)
	}

	return &TimingResult{
		ElapsedNS:    elapsed,
		RSSB:         rssKB * 1024,
		UserNS:       user,
		SystemNS:     system,
		PageFaults:   pageFaults,
		PageReclaims: pageReclaims,
	}, nil
}

func parseSecondsToNS(s string) (int64, error) {
	sec, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(sec * 1e9)), nil
}
