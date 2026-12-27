package changelog

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/testctx"
	"github.com/goreleaser/goreleaser/v2/internal/testlib"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/stretchr/testify/require"
)

// commitFile writes a file and commits it, so the commit touches that path.
func commitFile(tb testing.TB, path, msg string) {
	tb.Helper()
	require.NoError(tb, os.MkdirAll(filepath.Dir(path), 0o755))
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	require.NoError(tb, err)
	_, err = f.WriteString(msg + "\n")
	require.NoError(tb, err)
	require.NoError(tb, f.Close())
	testlib.GitAdd(tb)
	testlib.GitCommit(tb, msg)
}

// subprojectsRepo makes two subprojects whose commits interleave between the
// cluster subproject's two tags.
func subprojectsRepo(tb testing.TB) string {
	tb.Helper()
	folder := testlib.Mktmp(tb)
	testlib.GitInit(tb)
	commitFile(tb, "cluster/main.go", "cluster: first")
	testlib.GitTag(tb, "cluster/v1.0.0")
	commitFile(tb, "agent/main.go", "agent: add flag")
	commitFile(tb, "cluster/main.go", "cluster: fix leak")
	commitFile(tb, "README.md", "root: readme")
	commitFile(tb, "agent/main.go", "agent: fix typo")
	commitFile(tb, "cluster/sub/x.go", "cluster: nested change")
	testlib.GitTag(tb, "cluster/v1.1.0")
	return folder
}

func TestChangelogMonorepoDirDefaultsPaths(t *testing.T) {
	folder := subprojectsRepo(t)
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		Dist:     folder,
		Monorepo: config.Monorepo{TagPrefix: "cluster/", Dir: "cluster"},
	}, testctx.WithCurrentTag("cluster/v1.1.0"), testctx.WithPreviousTag("cluster/v1.0.0"))

	require.NoError(t, Pipe{}.Default(ctx))
	require.Equal(t, []string{"cluster"}, ctx.Config.Changelog.Paths)
	require.NoError(t, Pipe{}.Run(ctx))
	require.Contains(t, ctx.ReleaseNotes, "cluster: fix leak")
	require.Contains(t, ctx.ReleaseNotes, "cluster: nested change")
	require.NotContains(t, ctx.ReleaseNotes, "cluster: first")
	require.NotContains(t, ctx.ReleaseNotes, "agent:")
	require.NotContains(t, ctx.ReleaseNotes, "root:")
}

func TestChangelogExplicitPaths(t *testing.T) {
	folder := subprojectsRepo(t)
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		Dist:      folder,
		Monorepo:  config.Monorepo{TagPrefix: "cluster/", Dir: "cluster"},
		Changelog: config.Changelog{Paths: []string{"agent/", "README.md"}},
	}, testctx.WithCurrentTag("cluster/v1.1.0"), testctx.WithPreviousTag("cluster/v1.0.0"))

	require.NoError(t, Pipe{}.Default(ctx))
	require.Equal(t, []string{"agent/", "README.md"}, ctx.Config.Changelog.Paths)
	require.NoError(t, Pipe{}.Run(ctx))
	require.Contains(t, ctx.ReleaseNotes, "agent: add flag")
	require.Contains(t, ctx.ReleaseNotes, "agent: fix typo")
	require.Contains(t, ctx.ReleaseNotes, "root: readme")
	require.NotContains(t, ctx.ReleaseNotes, "cluster:")
}

func TestChangelogPathsWithoutPreviousTag(t *testing.T) {
	folder := subprojectsRepo(t)
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		Dist:      folder,
		Changelog: config.Changelog{Paths: []string{"cluster"}},
	}, testctx.WithCurrentTag("cluster/v1.1.0"))

	require.NoError(t, Pipe{}.Default(ctx))
	require.NoError(t, Pipe{}.Run(ctx))
	require.Contains(t, ctx.ReleaseNotes, "cluster: first")
	require.Contains(t, ctx.ReleaseNotes, "cluster: nested change")
	require.NotContains(t, ctx.ReleaseNotes, "agent:")
}

func TestChangelogNoPathsListsEverything(t *testing.T) {
	folder := subprojectsRepo(t)
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		Dist:     folder,
		Monorepo: config.Monorepo{TagPrefix: "cluster/"},
	}, testctx.WithCurrentTag("cluster/v1.1.0"), testctx.WithPreviousTag("cluster/v1.0.0"))

	require.NoError(t, Pipe{}.Default(ctx))
	require.Empty(t, ctx.Config.Changelog.Paths)
	require.NoError(t, Pipe{}.Run(ctx))
	require.Contains(t, ctx.ReleaseNotes, "agent: add flag")
	require.Contains(t, ctx.ReleaseNotes, "cluster: fix leak")
	require.Contains(t, ctx.ReleaseNotes, "root: readme")
}
