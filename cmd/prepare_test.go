package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/state"
	"github.com/goreleaser/goreleaser/v2/internal/testlib"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

// fakeGitHub is just enough of the GitHub API for a release to be created
// and its assets uploaded. It records what it was asked to do.
type fakeGitHub struct {
	mu       sync.Mutex
	created  int
	uploads  []string
	requests []string
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	w.Header().Set("Content-Type", "application/json")
	const release = `{"id":1,"tag_name":"v0.0.3","draft":true,"html_url":"https://example.com/goreleaser/fake/releases/v0.0.3","upload_url":"%s/api/uploads/repos/goreleaser/fake/releases/1/assets{?name,label}"}`
	switch {
	case strings.HasSuffix(r.URL.Path, "/rate_limit"):
		fmt.Fprint(w, `{"resources":{"core":{"limit":5000,"remaining":5000}}}`)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/releases/tags/v0.0.3"):
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"Not Found"}`)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/repos/goreleaser/fake/releases"):
		f.created++
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, release, "http://"+r.Host)
	case r.Method == http.MethodPatch && strings.HasSuffix(r.URL.Path, "/releases/1"):
		fmt.Fprintf(w, release, "http://"+r.Host)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/releases/1/assets"):
		f.uploads = append(f.uploads, r.URL.Query().Get("name"))
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"id":1}`)
	default:
		fmt.Fprint(w, `{}`)
	}
}

func (f *fakeGitHub) snapshot() (int, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	uploads := slices.Clone(f.uploads)
	slices.Sort(uploads)
	return f.created, uploads
}

// setupPrepare creates a releasable project whose releases go to a fake
// GitHub, and returns that fake.
func setupPrepare(tb testing.TB) *fakeGitHub {
	tb.Helper()
	return setupFakeRelease(tb, `builds:
- binary: fake
  goos: [linux]
  goarch: [amd64]
archives:
- formats: [tar]
`)
}

// setupFakeRelease is [setupPrepare] with the given builds and packaging
// configuration.
func setupFakeRelease(tb testing.TB, cfg string) *fakeGitHub {
	tb.Helper()
	setup(tb)
	fake := &fakeGitHub{}
	srv := httptest.NewServer(fake)
	tb.Cleanup(srv.Close)
	tb.Setenv("GITHUB_TOKEN", "fake-token")
	createFile(tb, "goreleaser.yml", fmt.Sprintf(`version: 2
%[2]s
release:
  github:
    owner: goreleaser
    name: fake
github_urls:
  api: %[1]s/api/v3/
  upload: %[1]s/api/uploads/
  download: %[1]s/
`, srv.URL, cfg))
	// as in any real project: a split must not see the dist directory of
	// an earlier split on the same checkout as a dirty tree.
	createFile(tb, ".gitignore", "dist/\n")
	testlib.GitAdd(tb)
	testlib.GitCommit(tb, "point releases at the fake")
	testlib.GitTag(tb, "v0.0.3")
	return fake
}

func TestPrepareThenPublish(t *testing.T) {
	fake := setupPrepare(t)

	prepare := newReleaseCmd()
	prepare.cmd.SetArgs([]string{"--prepare", "--timeout=1m", "--parallelism=2"})
	require.NoError(t, prepare.cmd.Execute())

	created, uploads := fake.snapshot()
	require.Zero(t, created, "prepare must not create the release")
	require.Empty(t, uploads, "prepare must not upload anything")
	require.FileExists(t, "dist/fake_0.0.3_checksums.txt")
	require.FileExists(t, filepath.Join("dist", state.FileName))

	saved, err := state.Read("dist")
	require.NoError(t, err)
	require.Equal(t, "0.0.3", saved.Version)
	require.Equal(t, "v0.0.3", saved.Git.CurrentTag)
	require.NotEmpty(t, saved.ReleaseNotes, "the changelog is part of preparing")
	bts, err := os.ReadFile(filepath.Join("dist", state.FileName))
	require.NoError(t, err)
	require.NotContains(t, string(bts), "fake-token", "the state must never hold a token")

	publish := newPublishCmd()
	publish.cmd.SetArgs([]string{"--timeout=1m"})
	require.NoError(t, publish.cmd.Execute())

	created, uploads = fake.snapshot()
	require.Equal(t, 1, created)
	require.Equal(t, []string{
		"fake_0.0.3_checksums.txt",
		"fake_0.0.3_linux_amd64.tar",
	}, uploads)

	// publish hands the release URL to a later announce.
	saved, err = state.Read("dist")
	require.NoError(t, err)
	require.Contains(t, saved.ReleaseURL, "/goreleaser/fake/releases/tag/v0.0.3")

	announce := newAnnounceCmd()
	announce.cmd.SetArgs([]string{"--timeout=1m"})
	require.NoError(t, announce.cmd.Execute())
	created, _ = fake.snapshot()
	require.Equal(t, 1, created, "announce must not release again")
}

func TestPrepareThenContinue(t *testing.T) {
	fake := setupPrepare(t)

	prepare := newReleaseCmd()
	prepare.cmd.SetArgs([]string{"--prepare", "--timeout=1m"})
	require.NoError(t, prepare.cmd.Execute())

	// the prepared dist directory can be moved, e.g. to another job.
	require.NoError(t, os.Rename("dist", "elsewhere"))

	cont := newContinueCmd()
	cont.cmd.SetArgs([]string{"--dist=elsewhere", "--timeout=1m"})
	require.NoError(t, cont.cmd.Execute())

	created, uploads := fake.snapshot()
	require.Equal(t, 1, created)
	require.Equal(t, []string{
		"fake_0.0.3_checksums.txt",
		"fake_0.0.3_linux_amd64.tar",
	}, uploads)
}

func TestPublishWithoutPrepare(t *testing.T) {
	for name, newCmd := range map[string]func() *cobra.Command{
		"publish":  func() *cobra.Command { return newPublishCmd().cmd },
		"announce": func() *cobra.Command { return newAnnounceCmd().cmd },
		"continue": func() *cobra.Command { return newContinueCmd().cmd },
	} {
		t.Run(name, func(t *testing.T) {
			fake := setupPrepare(t)
			cmd := newCmd()
			cmd.SetArgs([]string{"--timeout=1m"})
			err := cmd.Execute()
			require.ErrorIs(t, err, state.ErrNotFound)
			require.ErrorContains(t, err, "release --prepare")
			created, uploads := fake.snapshot()
			require.Zero(t, created)
			require.Empty(t, uploads)
		})
	}
}

func TestPrepareSnapshotIsNotPublished(t *testing.T) {
	fake := setupPrepare(t)

	prepare := newReleaseCmd()
	prepare.cmd.SetArgs([]string{"--prepare", "--snapshot", "--timeout=1m"})
	require.NoError(t, prepare.cmd.Execute())

	publish := newPublishCmd()
	publish.cmd.SetArgs([]string{"--timeout=1m"})
	require.NoError(t, publish.cmd.Execute())

	created, uploads := fake.snapshot()
	require.Zero(t, created, "a snapshot is never published")
	require.Empty(t, uploads)
}

func TestPrepareStateIsJSON(t *testing.T) {
	setupPrepare(t)
	prepare := newReleaseCmd()
	prepare.cmd.SetArgs([]string{"--prepare", "--snapshot", "--timeout=1m"})
	require.NoError(t, prepare.cmd.Execute())

	bts, err := os.ReadFile(filepath.Join("dist", state.FileName))
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(bts, &raw))
	for _, key := range []string{"format", "config", "git", "version", "date", "artifacts"} {
		require.Contains(t, raw, key)
	}
}
