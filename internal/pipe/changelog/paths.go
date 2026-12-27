package changelog

import (
	"github.com/caarlos0/log"
	"github.com/goreleaser/goreleaser/v2/internal/monorepo"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
)

// setDefaultPaths limits a monorepo subproject's changelog to the commits
// that touched its directory, unless changelog.paths says otherwise.
func setDefaultPaths(ctx *context.Context) {
	if len(ctx.Config.Changelog.Paths) == 0 {
		if dir := monorepo.Dir(ctx); dir != "" {
			ctx.Config.Changelog.Paths = []string{dir}
		}
	}
	if len(ctx.Config.Changelog.Paths) > 0 && !usesGit(ctx) {
		log.Warnf("changelog.paths only applies to changelog.use: git, it is ignored with %q", ctx.Config.Changelog.Use)
	}
}

func usesGit(ctx *context.Context) bool {
	return ctx.Config.Changelog.Use == "" || ctx.Config.Changelog.Use == useGit
}

// pathArgs restricts a `git log` to the commits touching changelog.paths.
func pathArgs(ctx *context.Context) []string {
	if len(ctx.Config.Changelog.Paths) == 0 {
		return nil
	}
	return append([]string{"--"}, ctx.Config.Changelog.Paths...)
}
