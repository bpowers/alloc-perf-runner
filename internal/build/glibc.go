package build

import (
	"context"
)

type GlibcBuilder struct{}

func (b *GlibcBuilder) Name() string {
	return "glibc"
}

func (b *GlibcBuilder) Build(_ context.Context, _ string) (*BuildResult, error) {
	return &BuildResult{
		BuildConfig: "system allocator (no build)",
		Cleanup:     func() {},
	}, nil
}
