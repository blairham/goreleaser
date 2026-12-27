package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/state"
	"github.com/stretchr/testify/require"
)

const splitByGoosConfig = `partial:
  by: goos
builds:
- binary: fake
  goos: [linux, darwin, windows]
  goarch: [amd64]
archives:
- formats: [tar]
`

// runSplit runs `goreleaser release --split` with the given environment,
// as one machine of a split release would.
func runSplit(t *testing.T, env map[string]string, args ...string) error {
	t.Helper()
	for _, k := range []string{"GOOS", "GGOOS", "GOARCH", "GGOARCH", "TARGET"} {
		t.Setenv(k, env[k])
	}
	cmd := newReleaseCmd()
	cmd.cmd.SetArgs(append([]string{"--split", "--timeout=1m"}, args...))
	return cmd.cmd.Execute()
}

func TestSplitByGoosThenMerge(t *testing.T) {
	fake := setupFakeRelease(t, splitByGoosConfig)

	for _, goos := range []string{"linux", "darwin", "windows"} {
		require.NoError(t, runSplit(t, map[string]string{"GGOOS": goos}))
	}

	// each split built its own platform, into its own dist directory.
	for _, goos := range []string{"linux", "darwin", "windows"} {
		matches, err := filepath.Glob(filepath.Join("dist", goos, "*.tar"))
		require.NoError(t, err)
		require.Equal(t, []string{filepath.Join("dist", goos, "fake_0.0.3_"+goos+"_amd64.tar")}, matches)
		f, err := state.Read(filepath.Join("dist", goos))
		require.NoError(t, err)
		require.Equal(t, goos, f.Split)
		require.Equal(t, map[string][]string{"fake": {goos + "_amd64_v1"}}, f.Targets)
	}
	require.NoFileExists(t, filepath.Join("dist", "fake_0.0.3_checksums.txt"), "checksums are the merge's job")
	created, uploads := fake.snapshot()
	require.Zero(t, created, "a split never publishes")
	require.Empty(t, uploads)

	cont := newContinueCmd()
	cont.cmd.SetArgs([]string{"--merge", "--timeout=1m"})
	require.NoError(t, cont.cmd.Execute())

	created, uploads = fake.snapshot()
	require.Equal(t, 1, created)
	require.Equal(t, []string{
		"fake_0.0.3_checksums.txt",
		"fake_0.0.3_darwin_amd64.tar",
		"fake_0.0.3_linux_amd64.tar",
		"fake_0.0.3_windows_amd64.tar",
	}, uploads)

	sums, err := os.ReadFile(filepath.Join("dist", "fake_0.0.3_checksums.txt"))
	require.NoError(t, err)
	for _, goos := range []string{"linux", "darwin", "windows"} {
		require.Contains(t, string(sums), "fake_0.0.3_"+goos+"_amd64.tar")
	}
	merged, err := state.Read("dist")
	require.NoError(t, err)
	require.True(t, merged.Merged)
	require.NotEmpty(t, merged.ReleaseNotes, "the changelog is the merge's job")
}

func TestSplitThenPublishAndAnnounceMerge(t *testing.T) {
	fake := setupFakeRelease(t, splitByGoosConfig)
	for _, goos := range []string{"linux", "darwin", "windows"} {
		require.NoError(t, runSplit(t, map[string]string{"GOOS": goos}))
	}

	publish := newPublishCmd()
	publish.cmd.SetArgs([]string{"--merge", "--timeout=1m"})
	require.NoError(t, publish.cmd.Execute())

	announce := newAnnounceCmd()
	announce.cmd.SetArgs([]string{"--merge", "--timeout=1m"})
	require.NoError(t, announce.cmd.Execute())

	created, uploads := fake.snapshot()
	require.Equal(t, 1, created)
	require.Len(t, uploads, 4)
}

func TestSplitByTarget(t *testing.T) {
	fake := setupFakeRelease(t, `partial:
  by: target
builds:
- binary: fake
  goos: [linux]
  goarch: [amd64, arm64]
archives:
- formats: [tar]
`)
	require.NoError(t, runSplit(t, map[string]string{"GGOOS": "linux", "GGOARCH": "arm64"}))
	require.NoError(t, runSplit(t, map[string]string{"TARGET": "linux_amd64_v1"}))

	arm, err := state.Read(filepath.Join("dist", "linux_arm64_v8.0"))
	require.NoError(t, err)
	require.Equal(t, map[string][]string{"fake": {"linux_arm64_v8.0"}}, arm.Targets)
	amd, err := state.Read(filepath.Join("dist", "linux_amd64_v1"))
	require.NoError(t, err)
	require.Equal(t, map[string][]string{"fake": {"linux_amd64_v1"}}, amd.Targets)

	cont := newContinueCmd()
	cont.cmd.SetArgs([]string{"--merge", "--timeout=1m"})
	require.NoError(t, cont.cmd.Execute())
	_, uploads := fake.snapshot()
	require.Equal(t, []string{
		"fake_0.0.3_checksums.txt",
		"fake_0.0.3_linux_amd64.tar",
		"fake_0.0.3_linux_arm64.tar",
	}, uploads)
}

func TestMergeMissingSplit(t *testing.T) {
	fake := setupFakeRelease(t, splitByGoosConfig)
	require.NoError(t, runSplit(t, map[string]string{"GGOOS": "linux"}))
	require.NoError(t, runSplit(t, map[string]string{"GGOOS": "darwin"}))

	cont := newContinueCmd()
	cont.cmd.SetArgs([]string{"--merge", "--timeout=1m"})
	err := cont.cmd.Execute()
	require.ErrorContains(t, err, "missing split: no split built fake:windows_amd64_v1")
	created, _ := fake.snapshot()
	require.Zero(t, created)
}

func TestMergeWithoutSplits(t *testing.T) {
	setupFakeRelease(t, splitByGoosConfig)
	cont := newContinueCmd()
	cont.cmd.SetArgs([]string{"--merge", "--timeout=1m"})
	err := cont.cmd.Execute()
	require.ErrorIs(t, err, state.ErrNoSplits)
	require.ErrorContains(t, err, "release --split")
}

func TestSplitMatchesNothing(t *testing.T) {
	setupFakeRelease(t, splitByGoosConfig)
	err := runSplit(t, map[string]string{"GGOOS": "freebsd"})
	require.ErrorContains(t, err, `split "freebsd" matches none of the build targets`)
}

func TestSplitInvalidBy(t *testing.T) {
	setupFakeRelease(t, `partial:
  by: arch
builds:
- binary: fake
  goos: [linux]
  goarch: [amd64]
`)
	err := runSplit(t, nil)
	require.ErrorContains(t, err, `invalid partial.by "arch"`)
}

func TestSplitAndPrepareExclusive(t *testing.T) {
	setupFakeRelease(t, splitByGoosConfig)
	cmd := newReleaseCmd()
	cmd.cmd.SetArgs([]string{"--split", "--prepare"})
	require.Error(t, cmd.cmd.Execute())
}
