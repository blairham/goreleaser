package state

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

var mergeTargets = []string{"linux_amd64_v1", "linux_arm64_v8.0", "darwin_arm64_v8.0", "windows_amd64_v1"}

// writeSplit writes the state of one split into dist/<name>, as `release
// --split` would, with one archive per target and a meta archive that
// every split makes alike.
func writeSplit(t *testing.T, dist, name string, targets []string, edit ...func(*context.Context)) {
	t.Helper()
	dir := filepath.Join(dist, name)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		Version:     2,
		ProjectName: "fake",
		Dist:        dir,
		Builds:      []config.Build{{ID: "fake", Builder: "go", Targets: mergeTargets}},
	})
	ctx.Git = context.GitInfo{CurrentTag: "v1.0.0", FullCommit: "abc"}
	ctx.Version = "1.0.0"
	ctx.Partial = true
	ctx.PartialTarget = name
	for _, e := range edit {
		e(ctx)
	}
	for _, target := range targets {
		goos, goarch, _ := cut(target)
		path := filepath.Join(dir, "fake_"+target+".tar.gz")
		require.NoError(t, os.WriteFile(path, []byte(target), 0o644))
		ctx.Artifacts.Add(&artifact.Artifact{
			Name: "fake_" + target + ".tar.gz", Path: path,
			Goos: goos, Goarch: goarch, Target: target,
			Type: artifact.UploadableArchive,
		})
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "fake_docs.tar.gz"), []byte("docs"), 0o644))
	ctx.Artifacts.Add(&artifact.Artifact{
		Name: "fake_docs.tar.gz", Path: filepath.Join(dir, "fake_docs.tar.gz"),
		Type: artifact.UploadableArchive,
	})
	ctx.Artifacts.Add(&artifact.Artifact{
		Name: "metadata.json", Path: filepath.Join(dir, "metadata.json"),
		Type: artifact.Metadata,
	})
	f, err := Capture(ctx)
	require.NoError(t, err)
	f.Split = name
	f.SplitBy = "goos"
	f.Targets = map[string][]string{"fake": targets}
	require.NoError(t, f.WriteTo(dir))
}

func cut(target string) (string, string, string) {
	var parts [3]string
	i := 0
	for _, c := range target {
		if c == '_' && i < 2 {
			i++
			continue
		}
		parts[i] += string(c)
	}
	return parts[0], parts[1], parts[2]
}

func threeSplits(t *testing.T, edit ...func(*context.Context)) string {
	t.Helper()
	t.Chdir(t.TempDir())
	writeSplit(t, "dist", "linux", []string{"linux_amd64_v1", "linux_arm64_v8.0"})
	writeSplit(t, "dist", "darwin", []string{"darwin_arm64_v8.0"}, edit...)
	writeSplit(t, "dist", "windows", []string{"windows_amd64_v1"})
	return "dist"
}

func TestMerge(t *testing.T) {
	dist := threeSplits(t)
	// a top-level state from an earlier merge, and directories made by
	// merge-phase pipes, are not splits.
	require.NoError(t, os.MkdirAll(filepath.Join(dist, "homebrew"), 0o755))
	require.NoError(t, os.WriteFile(Path(dist), []byte(`{"format":1}`), 0o644))

	splits, err := Splits(dist)
	require.NoError(t, err)
	require.Len(t, splits, 3)
	require.Equal(t, []string{"darwin", "linux", "windows"}, splitNames(splits))

	merged, err := Merge(splits)
	require.NoError(t, err)
	require.True(t, merged.Merged)
	require.Empty(t, merged.Split)
	require.False(t, merged.Partial)

	cfg, err := merged.Project()
	require.NoError(t, err)
	ctx := testctx.WrapWithCfg(t.Context(), cfg)
	merged.Restore(ctx, dist)

	var names, paths []string
	for _, a := range ctx.Artifacts.List() {
		require.NotEqual(t, artifact.Metadata, a.Type, "the splits' metadata.json are replaced by the merge's")
		names = append(names, a.Name)
		paths = append(paths, filepath.ToSlash(a.Path))
		require.FileExists(t, a.Path)
	}
	require.ElementsMatch(t, []string{
		"fake_darwin_arm64_v8.0.tar.gz",
		"fake_docs.tar.gz", // only once
		"fake_linux_amd64_v1.tar.gz",
		"fake_linux_arm64_v8.0.tar.gz",
		"fake_windows_amd64_v1.tar.gz",
	}, names)
	require.Contains(t, paths, "dist/linux/fake_linux_arm64_v8.0.tar.gz")
	require.Contains(t, paths, "dist/windows/fake_windows_amd64_v1.tar.gz")
}

func TestMergeMissingSplit(t *testing.T) {
	t.Chdir(t.TempDir())
	writeSplit(t, "dist", "linux", []string{"linux_amd64_v1", "linux_arm64_v8.0"})
	writeSplit(t, "dist", "windows", []string{"windows_amd64_v1"})
	splits, err := Splits("dist")
	require.NoError(t, err)
	_, err = Merge(splits)
	require.ErrorContains(t, err, "missing split: no split built fake:darwin_arm64_v8.0 (splits found: linux, windows)")
}

func TestMergeDifferentReleases(t *testing.T) {
	for name, edit := range map[string]func(*context.Context){
		"version": func(ctx *context.Context) { ctx.Version = "1.0.1" },
		"commit":  func(ctx *context.Context) { ctx.Git.FullCommit = "def" },
		"tag":     func(ctx *context.Context) { ctx.Git.CurrentTag = "v1.0.1" },
	} {
		t.Run(name, func(t *testing.T) {
			dist := threeSplits(t, edit)
			splits, err := Splits(dist)
			require.NoError(t, err)
			_, err = Merge(splits)
			require.ErrorContains(t, err, "are not the same release: "+name)
		})
	}
}

func TestMergeSameTargetTwice(t *testing.T) {
	dist := threeSplits(t)
	writeSplit(t, dist, "linux2", []string{"linux_arm64_v8.0"})
	splits, err := Splits(dist)
	require.NoError(t, err)
	_, err = Merge(splits)
	require.ErrorContains(t, err, `splits "linux" and "linux2" both built fake:linux_arm64_v8.0`)
}

func TestSplitsNone(t *testing.T) {
	dist := t.TempDir()
	_, err := Splits(dist)
	require.ErrorIs(t, err, ErrNoSplits)

	_, err = Splits(filepath.Join(dist, "nope"))
	require.ErrorIs(t, err, ErrNoSplits)

	_, err = Merge(nil)
	require.ErrorIs(t, err, ErrNoSplits)
}

func TestSplitsNotASplit(t *testing.T) {
	dist := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dist, "linux"), 0o755))
	require.NoError(t, os.WriteFile(Path(filepath.Join(dist, "linux")), []byte(`{"format":1}`), 0o644))
	_, err := Splits(dist)
	require.ErrorContains(t, err, "was not written by `goreleaser release --split`")
}

func TestSplitsMovedDirectory(t *testing.T) {
	dist := threeSplits(t)
	// e.g. a CI download into dist/<artifact name>
	require.NoError(t, os.Rename(filepath.Join(dist, "windows"), filepath.Join(dist, "dist-windows")))
	splits, err := Splits(dist)
	require.NoError(t, err)
	merged, err := Merge(splits)
	require.NoError(t, err)
	cfg, err := merged.Project()
	require.NoError(t, err)
	ctx := testctx.WrapWithCfg(t.Context(), cfg)
	merged.Restore(ctx, dist)
	var found bool
	for _, a := range ctx.Artifacts.List() {
		require.FileExists(t, a.Path)
		found = found || filepath.ToSlash(a.Path) == "dist/dist-windows/fake_windows_amd64_v1.tar.gz"
	}
	require.True(t, found)
}

func TestSplitsCorrupt(t *testing.T) {
	dist := threeSplits(t)
	require.NoError(t, os.WriteFile(Path(filepath.Join(dist, "linux")), []byte("{"), 0o644))
	_, err := Splits(dist)
	require.ErrorContains(t, err, "could not parse release state")
}
