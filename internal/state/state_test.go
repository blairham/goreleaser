package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/goreleaser/goreleaser/v2/internal/artifact"
	"github.com/goreleaser/goreleaser/v2/internal/skips"
	"github.com/goreleaser/goreleaser/v2/internal/testctx"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/goreleaser/goreleaser/v2/pkg/config/includes"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
	"github.com/stretchr/testify/require"
)

func prepared(t *testing.T, dist string) *context.Context {
	t.Helper()
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		Version:     2,
		ProjectName: "fake",
		Dist:        dist,
		Release: config.Release{
			GitHub: config.Repo{Owner: "o", Name: "n"},
		},
	})
	ctx.Git = context.GitInfo{CurrentTag: "v1.2.3", Commit: "abc", FullCommit: "abcdef"}
	ctx.Version = "1.2.3"
	ctx.Date = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	ctx.Semver = context.Semver{Major: 1, Minor: 2, Patch: 3}
	ctx.ReleaseNotes = "notes"
	ctx.Token = "secret-token"
	ctx.Env["SECRET"] = "secret-env"
	skips.Set(ctx, skips.Docker)
	ctx.Artifacts.Add(&artifact.Artifact{
		Name:   "fake_linux_amd64.tar.gz",
		Path:   filepath.Join(dist, "fake_linux_amd64.tar.gz"),
		Goos:   "linux",
		Goarch: "amd64",
		Type:   artifact.UploadableArchive,
		Extra: map[string]any{
			artifact.ExtraID:       "default",
			artifact.ExtraBinaries: []string{"fake"},
		},
	})
	ctx.Artifacts.Add(&artifact.Artifact{
		Name: "ghcr.io/o/n:1.2.3",
		Path: "ghcr.io/o/n:1.2.3",
		Type: artifact.DockerImage,
	})
	ctx.Artifacts.Add(&artifact.Artifact{
		Name: "LICENSE",
		Path: "LICENSE",
		Type: artifact.UploadableFile,
	})
	return ctx
}

func TestRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.Mkdir("dist", 0o755))
	ctx := prepared(t, "dist")
	require.NoError(t, Write(ctx))

	bts, err := os.ReadFile(Path("dist"))
	require.NoError(t, err)
	require.NotContains(t, string(bts), "secret-token")
	require.NotContains(t, string(bts), "secret-env")

	f, err := Read("dist")
	require.NoError(t, err)
	cfg, err := f.Project()
	require.NoError(t, err)
	require.Equal(t, "fake", cfg.ProjectName)
	require.Equal(t, "o", cfg.Release.GitHub.Owner)

	got := testctx.WrapWithCfg(t.Context(), cfg)
	f.Restore(got, "dist")
	require.Equal(t, ctx.Git, got.Git)
	require.Equal(t, "1.2.3", got.Version)
	require.True(t, ctx.Date.Equal(got.Date))
	require.Equal(t, ctx.Semver, got.Semver)
	require.Equal(t, "notes", got.ReleaseNotes)
	require.True(t, skips.Any(got, skips.Docker))
	require.False(t, skips.Any(got, skips.Publish))
	require.Empty(t, got.Token)

	list := got.Artifacts.List()
	require.Len(t, list, 3)
	archive := list[0]
	require.Equal(t, filepath.Join("dist", "fake_linux_amd64.tar.gz"), filepath.FromSlash(archive.Path))
	require.Equal(t, artifact.UploadableArchive, archive.Type)
	require.Equal(t, "default", archive.ID())
	require.Equal(t, []string{"fake"}, artifact.MustExtra[[]string](*archive, artifact.ExtraBinaries))
	require.Equal(t, "ghcr.io/o/n:1.2.3", list[1].Path)
	require.Equal(t, "LICENSE", list[2].Path)
}

func TestRestoreElsewhere(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.Mkdir("dist", 0o755))
	require.NoError(t, Write(prepared(t, "dist")))

	// the dist directory is downloaded somewhere else on another machine.
	other := filepath.Join(t.TempDir(), "downloaded")
	require.NoError(t, os.Rename("dist", other))

	f, err := Read(other)
	require.NoError(t, err)
	cfg, err := f.Project()
	require.NoError(t, err)
	ctx := testctx.WrapWithCfg(t.Context(), cfg)
	f.Restore(ctx, other)
	require.Equal(t, other, ctx.Config.Dist)

	list := ctx.Artifacts.List()
	require.Len(t, list, 3)
	require.Equal(t, filepath.Join(other, "fake_linux_amd64.tar.gz"), filepath.FromSlash(list[0].Path))
	require.Equal(t, "ghcr.io/o/n:1.2.3", list[1].Path, "image references are not paths")
	require.Equal(t, "LICENSE", list[2].Path, "files outside dist stay relative to the repository")
}

func TestAbsoluteDist(t *testing.T) {
	t.Chdir(t.TempDir())
	dist := filepath.Join(t.TempDir(), "out")
	require.NoError(t, os.Mkdir(dist, 0o755))
	require.NoError(t, Write(prepared(t, dist)))

	f, err := Read(dist)
	require.NoError(t, err)
	require.Equal(t, "fake_linux_amd64.tar.gz", f.Artifacts[0].InDist)
	require.Empty(t, f.Artifacts[1].InDist)
	require.Empty(t, f.Artifacts[2].InDist)
}

func TestReadMissing(t *testing.T) {
	_, err := Read(t.TempDir())
	require.ErrorIs(t, err, ErrNotFound)
}

func TestReadInvalid(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(Path(dir), []byte("{"), 0o644))
	_, err := Read(dir)
	require.ErrorContains(t, err, "could not parse release state")
}

func TestReadOtherFormat(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(Path(dir), []byte(`{"format":99}`), 0o644))
	_, err := Read(dir)
	require.ErrorContains(t, err, "has format 99")
}

func TestProjectInvalid(t *testing.T) {
	f := &File{Config: "not: [valid"}
	_, err := f.Project()
	require.ErrorContains(t, err, "could not load the saved configuration")
}

func TestIncludesAreNotSaved(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.Mkdir("dist", 0o755))
	ctx := prepared(t, "dist")
	// the fragment is gone by the time the release is resumed: reading it
	// again would fail.
	ctx.Config.Includes = []config.Include{{FromFile: &includes.IncludeFromFile{Path: "gone.yaml"}}}
	require.NoError(t, Write(ctx))

	f, err := Read("dist")
	require.NoError(t, err)
	require.NotContains(t, f.Config, "gone.yaml")
	_, err = f.Project()
	require.NoError(t, err)
	require.Len(t, ctx.Config.Includes, 1, "the running context is left alone")
}
