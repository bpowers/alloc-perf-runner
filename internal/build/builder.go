package build

import (
	"context"
	"time"
)

type Builder interface {
	Name() string
	Build(ctx context.Context, ref string) (*BuildResult, error)
}

type BuildResult struct {
	SharedLib     string
	ExtraBinaries map[string]string
	CommitSHA     string
	CommitDate    time.Time
	BuildConfig   string
	Cleanup       func()
}
