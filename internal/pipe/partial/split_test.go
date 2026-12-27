package partial

import (
	"path/filepath"
	"runtime"
	"testing"

	_ "github.com/goreleaser/goreleaser/v2/internal/builders/golang" // registers the go builder
	"github.com/goreleaser/goreleaser/v2/internal/testctx"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
	"github.com/stretchr/testify/require"
)

func splitCtx(t *testing.T, by string) *context.Context {
	t.Helper()
	return testctx.WrapWithCfg(t.Context(), config.Project{
		Dist:   "dist",
		Builds: []config.Build{{Builder: "go"}},
	}, testctx.Partial, func(ctx *context.Context) {
		ctx.PartialBy = by
	})
}

func TestRunSplitByGoos(t *testing.T) {
	t.Run("GGOOS wins over GOOS", func(t *testing.T) {
		ctx := splitCtx(t, ByGoos)
		t.Setenv("GOOS", "linux")
		t.Setenv("GGOOS", "windows")
		t.Setenv("GGOARCH", "arm64")
		require.NoError(t, pipe.Run(ctx))
		require.Equal(t, "windows", ctx.PartialTarget, "the arch does not count when splitting by goos")
		require.Equal(t, ByGoos, ctx.PartialBy)
	})
	t.Run("GOOS", func(t *testing.T) {
		ctx := splitCtx(t, ByGoos)
		t.Setenv("GOOS", "darwin")
		require.NoError(t, pipe.Run(ctx))
		require.Equal(t, "darwin", ctx.PartialTarget)
	})
	t.Run("host", func(t *testing.T) {
		ctx := splitCtx(t, ByGoos)
		t.Setenv("GOOS", "")
		require.NoError(t, pipe.Run(ctx))
		require.Equal(t, runtime.GOOS, ctx.PartialTarget)
	})
	t.Run("TARGET wins", func(t *testing.T) {
		ctx := splitCtx(t, ByGoos)
		t.Setenv("GGOOS", "windows")
		t.Setenv("TARGET", "linux_arm64")
		require.NoError(t, pipe.Run(ctx))
		require.Equal(t, "linux_arm64", ctx.PartialTarget)
		require.Equal(t, ByTarget, ctx.PartialBy, "an exact target is built alone")
	})
}

func TestRunSplitByTarget(t *testing.T) {
	ctx := splitCtx(t, ByTarget)
	t.Setenv("GGOOS", "linux")
	t.Setenv("GGOARCH", "arm64")
	require.NoError(t, pipe.Run(ctx))
	require.Equal(t, "linux_arm64", ctx.PartialTarget)
	require.Equal(t, ByTarget, ctx.PartialBy)
}

func TestSplitDist(t *testing.T) {
	require.NotEmpty(t, SplitDist{}.String())

	t.Run("not split", func(t *testing.T) {
		ctx := testctx.Wrap(t.Context(), testctx.Partial)
		require.True(t, SplitDist{}.Skip(ctx), "build --single-target keeps its dist")
	})
	t.Run("goos", func(t *testing.T) {
		ctx := splitCtx(t, ByGoos)
		ctx.PartialTarget = "darwin"
		require.False(t, SplitDist{}.Skip(ctx))
		require.NoError(t, SplitDist{}.Run(ctx))
		require.Equal(t, filepath.Join("dist", "darwin"), ctx.Config.Dist)
	})
	t.Run("target is named after the full target", func(t *testing.T) {
		ctx := splitCtx(t, ByTarget)
		ctx.PartialTarget = "linux_amd64"
		require.NoError(t, SplitDist{}.Run(ctx))
		require.Equal(t, filepath.Join("dist", "linux_amd64_v1"), ctx.Config.Dist)
	})
	t.Run("odd characters", func(t *testing.T) {
		require.Equal(t, "a_b_c", SplitName("a/b:c"))
	})
}
