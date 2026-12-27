package build

import (
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/testctx"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/stretchr/testify/require"
)

func TestDefaultMonorepoDir(t *testing.T) {
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		ProjectName: "cluster",
		Monorepo:    config.Monorepo{TagPrefix: "cluster/", Dir: "cluster"},
		Builds: []config.Build{
			{ID: "implicit"},
			{ID: "explicit", Dir: "cluster/cmd"},
		},
	})
	require.NoError(t, Pipe{}.Default(ctx))
	require.Equal(t, "cluster", ctx.Config.Builds[0].Dir)
	require.Equal(t, "cluster/cmd", ctx.Config.Builds[1].Dir)
}

func TestDefaultMonorepoDirNoBuilds(t *testing.T) {
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		ProjectName: "cluster",
		Monorepo:    config.Monorepo{TagPrefix: "cluster/", Dir: "cluster"},
	})
	require.NoError(t, Pipe{}.Default(ctx))
	require.Equal(t, "cluster", ctx.Config.Builds[0].Dir)
}

func TestDefaultMonorepoPrefixOnly(t *testing.T) {
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		ProjectName: "cluster",
		Monorepo:    config.Monorepo{TagPrefix: "v"},
	})
	require.NoError(t, Pipe{}.Default(ctx))
	require.Equal(t, ".", ctx.Config.Builds[0].Dir)
}
