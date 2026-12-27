package checksums

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/artifact"
	"github.com/goreleaser/goreleaser/v2/internal/testctx"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
	"github.com/stretchr/testify/require"
)

// loaded mimics a checksum artifact read back from a saved release state:
// same fields, but no refresh function.
func loaded(ctx *context.Context) {
	for _, a := range ctx.Artifacts.Filter(artifact.ByType(artifact.Checksum)).List() {
		delete(a.Extra, artifact.ExtraRefresh)
	}
}

func TestReattachSingle(t *testing.T) {
	folder := t.TempDir()
	first := filepath.Join(folder, "first")
	require.NoError(t, os.WriteFile(first, []byte("one"), 0o644))
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		Dist:        folder,
		ProjectName: "p",
		Checksum:    config.Checksum{NameTemplate: "checksums.txt", Algorithm: "sha256"},
	})
	ctx.Artifacts.Add(&artifact.Artifact{Name: "first", Path: first, Type: artifact.UploadableFile})
	require.NoError(t, Pipe{}.Run(ctx))
	loaded(ctx)

	second := filepath.Join(folder, "second")
	require.NoError(t, os.WriteFile(second, []byte("two"), 0o644))
	ctx.Artifacts.Add(&artifact.Artifact{Name: "second", Path: second, Type: artifact.UploadableFile})

	require.NoError(t, Reattach(ctx))
	require.NoError(t, ctx.Artifacts.Refresh())

	bts, err := os.ReadFile(filepath.Join(folder, "checksums.txt"))
	require.NoError(t, err)
	require.Contains(t, string(bts), "  second\n", "an artifact added after loading must be checksummed")
}

func TestReattachSplit(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "file")
	require.NoError(t, os.WriteFile(file, []byte("one"), 0o644))
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		Dist:        folder,
		ProjectName: "p",
		Checksum:    config.Checksum{Split: true, NameTemplate: "{{ .ArtifactName }}.sha256", Algorithm: "sha256"},
	})
	ctx.Artifacts.Add(&artifact.Artifact{Name: "file", Path: file, Type: artifact.UploadableFile})
	require.NoError(t, Pipe{}.Run(ctx))
	loaded(ctx)
	sumPath := filepath.Join(folder, "file.sha256")
	before, err := os.ReadFile(sumPath)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(file, []byte("changed"), 0o644))
	require.NoError(t, Reattach(ctx))
	require.NoError(t, ctx.Artifacts.Refresh())

	after, err := os.ReadFile(sumPath)
	require.NoError(t, err)
	require.NotEqual(t, string(before), string(after))
}
