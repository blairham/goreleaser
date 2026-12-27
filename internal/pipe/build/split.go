package build

import (
	"github.com/caarlos0/log"
	"github.com/goreleaser/goreleaser/v2/internal/tmpl"
	builders "github.com/goreleaser/goreleaser/v2/pkg/build"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
)

// Targets returns the targets of the given build that this run builds:
// all of them, or only the ones of the current split.
func Targets(ctx *context.Context, build config.Build) []string {
	return filter(ctx, build)
}

// filterGoos keeps the targets whose OS is PartialTarget, for a release
// split by goos.
func filterGoos(ctx *context.Context, build config.Build) []string {
	builder := builders.For(build.Builder)
	var result []string
	for _, t := range build.Targets {
		target, err := builder.Parse(t)
		if err != nil {
			log.WithError(err).WithField("target", t).Warn("could not parse target")
			continue
		}
		if target.Fields()[tmpl.KeyOS] == ctx.PartialTarget {
			result = append(result, t)
		}
	}
	log.WithField("goos", ctx.PartialTarget).
		WithField("targets", result).
		Infof("partial build")
	return result
}
