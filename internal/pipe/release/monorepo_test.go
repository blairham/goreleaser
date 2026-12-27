package release

import (
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/client"
	"github.com/goreleaser/goreleaser/v2/internal/testctx"
	"github.com/goreleaser/goreleaser/v2/internal/testlib"
	"github.com/goreleaser/goreleaser/v2/internal/tmpl"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/stretchr/testify/require"
)

func TestDefaultMonorepo(t *testing.T) {
	testlib.Mktmp(t)
	testlib.GitInit(t)
	testlib.GitRemoteAdd(t, "git@github.com:goreleaser/goreleaser.git")

	ctx := testctx.WrapWithCfg(t.Context(),
		config.Project{
			ProjectName: "cluster",
			Monorepo:    config.Monorepo{TagPrefix: "cluster/", Dir: "cluster"},
			GitHubURLs: config.GitHubURLs{
				Download: "https://github.com",
			},
		},
		testctx.GitHubTokenType,
		testctx.WithCurrentTag("cluster/v1.2.0"))

	require.NoError(t, Pipe{}.Default(ctx))
	require.Equal(t, "https://github.com/goreleaser/goreleaser/releases/tag/cluster/v1.2.0", ctx.ReleaseURL)

	name, err := tmpl.New(ctx).Apply(ctx.Config.Release.NameTemplate)
	require.NoError(t, err)
	require.Equal(t, "cluster v1.2.0", name)

	// artifacts are downloaded from the release, which is tagged with the
	// full tag, prefix included.
	cli, err := client.NewReleaseClient(ctx)
	require.NoError(t, err)
	urlTmpl, err := cli.ReleaseURLTemplate(ctx)
	require.NoError(t, err)
	url, err := tmpl.New(ctx).WithExtraFields(tmpl.Fields{"ArtifactName": "a.tar.gz"}).Apply(urlTmpl)
	require.NoError(t, err)
	require.Equal(t, "https://github.com/goreleaser/goreleaser/releases/download/cluster%2Fv1.2.0/a.tar.gz", url)
}

func TestDefaultNameWithoutMonorepo(t *testing.T) {
	testlib.Mktmp(t)
	testlib.GitInit(t)
	testlib.GitRemoteAdd(t, "git@github.com:goreleaser/goreleaser.git")
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{ProjectName: "cluster"},
		testctx.GitHubTokenType,
		testctx.WithCurrentTag("v1.2.0"))
	require.NoError(t, Pipe{}.Default(ctx))
	require.Equal(t, "{{.Tag}}", ctx.Config.Release.NameTemplate)
}
