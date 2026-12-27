package git

import (
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/testctx"
	"github.com/goreleaser/goreleaser/v2/internal/testlib"
	"github.com/goreleaser/goreleaser/v2/internal/tmpl"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/stretchr/testify/require"
)

// interleavedRepo makes a repository holding the tags of two subprojects and
// of the root project, interleaved so that the nearest tag behind each
// subproject's current one always belongs to somebody else:
//
//	c1 cluster/v1.0.0
//	c2 agent/v2.0.0
//	c3 cluster/v1.1.0
//	c4 agent/v2.1.0 v9.0.0
//	c5 cluster/v1.2.0 agent/v2.2.0 v9.1.0   <- HEAD
func interleavedRepo(tb testing.TB) {
	tb.Helper()
	testlib.Mktmp(tb)
	testlib.GitInit(tb)
	testlib.GitRemoteAdd(tb, "git@github.com:foo/bar.git")
	testlib.GitCommit(tb, "c1")
	testlib.GitTag(tb, "cluster/v1.0.0")
	testlib.GitCommit(tb, "c2")
	testlib.GitTag(tb, "agent/v2.0.0")
	testlib.GitCommit(tb, "c3")
	testlib.GitTag(tb, "cluster/v1.1.0")
	testlib.GitCommit(tb, "c4")
	testlib.GitTag(tb, "agent/v2.1.0")
	testlib.GitTag(tb, "v9.0.0")
	testlib.GitCommit(tb, "c5")
	testlib.GitTag(tb, "cluster/v1.2.0")
	testlib.GitTag(tb, "agent/v2.2.0")
	testlib.GitTag(tb, "v9.1.0")
}

func TestMonorepoInterleavedTags(t *testing.T) {
	for _, tt := range []struct {
		prefix, current, previous, version, tag, prevTag string
	}{
		{"cluster/", "cluster/v1.2.0", "cluster/v1.1.0", "1.2.0", "v1.2.0", "v1.1.0"},
		{"agent/", "agent/v2.2.0", "agent/v2.1.0", "2.2.0", "v2.2.0", "v2.1.0"},
		{"v", "v9.1.0", "v9.0.0", "9.1.0", "9.1.0", "9.0.0"},
	} {
		t.Run(tt.prefix, func(t *testing.T) {
			interleavedRepo(t)
			ctx := testctx.WrapWithCfg(t.Context(), config.Project{
				Monorepo: config.Monorepo{TagPrefix: tt.prefix},
			})
			require.NoError(t, Pipe{}.Run(ctx))
			require.Equal(t, tt.current, ctx.Git.CurrentTag)
			require.Equal(t, tt.previous, ctx.Git.PreviousTag)
			require.Equal(t, tt.current, ctx.Git.Summary)
			require.Equal(t, tt.version, ctx.Version)

			for want, in := range map[string]string{
				tt.tag:      "{{ .Tag }}",
				tt.current:  "{{ .PrefixedTag }}",
				tt.prevTag:  "{{ .PreviousTag }}",
				tt.previous: "{{ .PrefixedPreviousTag }}",
				tt.version:  "{{ .Version }}",
			} {
				got, err := tmpl.New(ctx).Apply(in)
				require.NoError(t, err)
				require.Equal(t, want, got, in)
			}
			got, err := tmpl.New(ctx).Apply("{{ .Summary }} {{ .PrefixedSummary }}")
			require.NoError(t, err)
			require.Equal(t, tt.tag+" "+tt.current, got)
		})
	}
}

func TestMonorepoFirstTagHasNoPrevious(t *testing.T) {
	testlib.Mktmp(t)
	testlib.GitInit(t)
	testlib.GitRemoteAdd(t, "git@github.com:foo/bar.git")
	testlib.GitCommit(t, "c1")
	testlib.GitTag(t, "agent/v1.0.0")
	testlib.GitCommit(t, "c2")
	testlib.GitTag(t, "cluster/v0.1.0")
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		Monorepo: config.Monorepo{TagPrefix: "cluster/"},
	})
	require.NoError(t, Pipe{}.Run(ctx))
	require.Equal(t, "cluster/v0.1.0", ctx.Git.CurrentTag)
	require.Empty(t, ctx.Git.PreviousTag)
}

func TestMonorepoSnapshotFindsOwnTagBehindOthers(t *testing.T) {
	interleavedRepo(t)
	testlib.GitCommit(t, "c6")
	testlib.GitTag(t, "agent/v2.3.0")
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		Monorepo: config.Monorepo{TagPrefix: "cluster/"},
	}, testctx.Snapshot)
	testlib.AssertSkipped(t, Pipe{}.Run(ctx))
	require.Equal(t, "cluster/v1.2.0", ctx.Git.CurrentTag)
	require.Equal(t, "cluster/v1.1.0", ctx.Git.PreviousTag)
	require.Regexp(t, `^cluster/v1\.2\.0-1-g[0-9a-f]+$`, ctx.Git.Summary)
	require.Equal(t, "1.2.0", ctx.Version)
}

func TestMonorepoNoPrefixedTag(t *testing.T) {
	setup := func(t *testing.T) {
		t.Helper()
		testlib.Mktmp(t)
		testlib.GitInit(t)
		testlib.GitRemoteAdd(t, "git@github.com:foo/bar.git")
		testlib.GitCommit(t, "c1")
		testlib.GitTag(t, "v1.0.0")
		testlib.GitTag(t, "agent/v1.0.0")
	}
	cfg := config.Project{Monorepo: config.Monorepo{TagPrefix: "cluster/"}}

	t.Run("release", func(t *testing.T) {
		setup(t)
		ctx := testctx.WrapWithCfg(t.Context(), cfg)
		err := Pipe{}.Run(ctx)
		require.ErrorIs(t, err, ErrNoPrefixedTag{prefix: "cluster/"})
		require.EqualError(t, err, `git doesn't contain any tags starting with "cluster/" (monorepo.tag_prefix) - either add one, e.g. cluster/v0.1.0, or use --snapshot`)
	})

	t.Run("snapshot", func(t *testing.T) {
		setup(t)
		ctx := testctx.WrapWithCfg(t.Context(), cfg, testctx.Snapshot)
		testlib.AssertSkipped(t, Pipe{}.Run(ctx))
		require.Equal(t, "cluster/v0.0.0", ctx.Git.CurrentTag)
		require.Equal(t, "0.0.0", ctx.Version)
	})

	t.Run("not a repository", func(t *testing.T) {
		testlib.Mktmp(t)
		ctx := testctx.WrapWithCfg(t.Context(), cfg, testctx.Snapshot)
		testlib.AssertSkipped(t, Pipe{}.Run(ctx))
		require.Equal(t, "cluster/v0.0.0", ctx.Git.CurrentTag)
		require.Equal(t, "0.0.0", ctx.Version)
	})
}

func TestMonorepoTagsFromEnv(t *testing.T) {
	cfg := config.Project{Monorepo: config.Monorepo{TagPrefix: "cluster/"}}

	t.Run("prefixed", func(t *testing.T) {
		interleavedRepo(t)
		t.Setenv("GORELEASER_CURRENT_TAG", "cluster/v1.2.0")
		t.Setenv("GORELEASER_PREVIOUS_TAG", "cluster/v1.0.0")
		ctx := testctx.WrapWithCfg(t.Context(), cfg)
		require.NoError(t, Pipe{}.Run(ctx))
		require.Equal(t, "cluster/v1.2.0", ctx.Git.CurrentTag)
		require.Equal(t, "cluster/v1.0.0", ctx.Git.PreviousTag)
		require.Equal(t, "1.2.0", ctx.Version)
	})

	t.Run("current without prefix", func(t *testing.T) {
		interleavedRepo(t)
		t.Setenv("GORELEASER_CURRENT_TAG", "agent/v2.2.0")
		ctx := testctx.WrapWithCfg(t.Context(), cfg)
		require.EqualError(t, Pipe{}.Run(ctx), `GORELEASER_CURRENT_TAG is "agent/v2.2.0", which doesn't start with monorepo.tag_prefix "cluster/"`)
	})

	t.Run("previous without prefix", func(t *testing.T) {
		interleavedRepo(t)
		t.Setenv("GORELEASER_PREVIOUS_TAG", "v9.0.0")
		ctx := testctx.WrapWithCfg(t.Context(), cfg)
		require.NoError(t, Pipe{}.Run(ctx))
		require.Equal(t, "cluster/v1.2.0", ctx.Git.CurrentTag)
		// an unusable previous tag only costs the changelog its range, as
		// with any other failure to find one.
		require.Empty(t, ctx.Git.PreviousTag)
	})
}
