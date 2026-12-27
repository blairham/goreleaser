package includes

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestResolve(t *testing.T) {
	t.Setenv("INCLUDES_TEST_TOKEN", "s3cret")

	for name, tc := range map[string]struct {
		files   map[string]string // relative to a temp dir, {{dir}} and {{url}} expanded
		served  map[string]string // URL path -> body, {{dir}} and {{url}} expanded
		main    string
		want    string
		wantErr string
	}{
		"file include fills in missing keys": {
			files: map[string]string{"a.yaml": "dist: out\nsnapshot:\n  version_template: snap\n"},
			main:  "includes:\n  - from_file:\n      path: '{{dir}}/a.yaml'\nproject_name: p\n",
			want:  "includes:\n  - from_file:\n      path: '{{dir}}/a.yaml'\nproject_name: p\ndist: out\nsnapshot:\n  version_template: snap\n",
		},
		"main document overrides its includes": {
			files: map[string]string{"a.yaml": "project_name: fromfile\ndist: out\n"},
			main:  "includes:\n  - from_file:\n      path: '{{dir}}/a.yaml'\nproject_name: main\n",
			want:  "includes:\n  - from_file:\n      path: '{{dir}}/a.yaml'\nproject_name: main\ndist: out\n",
		},
		"later include overrides earlier one": {
			files: map[string]string{
				"a.yaml": "project_name: a\ndist: a\n",
				"b.yaml": "project_name: b\n",
			},
			main: "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n  - from_file: {path: '{{dir}}/b.yaml'}\n",
			want: "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n  - from_file: {path: '{{dir}}/b.yaml'}\nproject_name: b\ndist: a\n",
		},
		"mappings merge deeply, lists are replaced": {
			files: map[string]string{"a.yaml": "release:\n  draft: true\n  github: {owner: o, name: n}\nenv: [A=1, B=2]\n"},
			main:  "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\nrelease:\n  github: {name: m}\nenv: [C=3]\n",
			want:  "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\nrelease:\n  draft: true\n  github: {owner: o, name: m}\nenv: [C=3]\n",
		},
		"url include with env-expanded headers": {
			served: map[string]string{"/frag.yaml": "dist: remote\n"},
			main:   "includes:\n  - from_url:\n      url: '{{url}}/frag.yaml'\n      headers:\n        x-token: '${INCLUDES_TEST_TOKEN}'\n",
			want:   "includes:\n  - from_url:\n      url: '{{url}}/frag.yaml'\n      headers:\n        x-token: '${INCLUDES_TEST_TOKEN}'\ndist: remote\n",
		},
		"url without scheme is read from the GitHub raw base": {
			served: map[string]string{"/owner/repo/main/frag.yaml": "dist: shorthand\n"},
			main:   "includes:\n  - from_url: {url: owner/repo/main/frag.yaml}\n",
			want:   "includes:\n  - from_url: {url: owner/repo/main/frag.yaml}\ndist: shorthand\n",
		},
		"nested includes, the includer wins at every level": {
			files: map[string]string{
				"a.yaml": "includes:\n  - from_file: {path: '{{dir}}/b.yaml'}\ndist: a\n",
				"b.yaml": "dist: b\nproject_name: b\n",
			},
			main: "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n",
			want: "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\ndist: a\nproject_name: b\n",
		},
		"file includes a url": {
			files:  map[string]string{"a.yaml": "includes:\n  - from_url: {url: '{{url}}/r.yaml'}\n"},
			served: map[string]string{"/r.yaml": "dist: viaurl\n"},
			main:   "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n",
			want:   "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\ndist: viaurl\n",
		},
		"the same file twice is not a cycle": {
			files: map[string]string{
				"a.yaml": "includes:\n  - from_file: {path: '{{dir}}/c.yaml'}\n",
				"b.yaml": "includes:\n  - from_file: {path: '{{dir}}/c.yaml'}\n",
				"c.yaml": "dist: c\n",
			},
			main: "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n  - from_file: {path: '{{dir}}/b.yaml'}\n",
			want: "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n  - from_file: {path: '{{dir}}/b.yaml'}\ndist: c\n",
		},
		"anchors in a fragment are expanded": {
			files: map[string]string{"a.yaml": "x: &v {draft: true}\nrelease: *v\n"},
			main:  "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n",
			want:  "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\nx: {draft: true}\nrelease: {draft: true}\n",
		},
		"alias survives its anchor being overridden": {
			files: map[string]string{"a.yaml": "x: &v {draft: true}\nrelease: *v\n"},
			main:  "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\nx: 1\n",
			want:  "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\nx: 1\nrelease: {draft: true}\n",
		},
		"empty fragment is ignored": {
			files: map[string]string{"a.yaml": ""},
			main:  "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\ndist: d\n",
			want:  "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\ndist: d\n",
		},
		"cycle": {
			files: map[string]string{
				"a.yaml": "includes:\n  - from_file: {path: '{{dir}}/b.yaml'}\n",
				"b.yaml": "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n",
			},
			main:    "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n",
			wantErr: "cycle:",
		},
		"self include": {
			files:   map[string]string{"a.yaml": "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n"},
			main:    "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n",
			wantErr: "cycle:",
		},
		"missing file": {
			main:    "includes:\n  - from_file: {path: '{{dir}}/nope.yaml'}\n",
			wantErr: "nope.yaml",
		},
		"url not found": {
			main:    "includes:\n  - from_url: {url: '{{url}}/nope.yaml'}\n",
			wantErr: "unexpected status 404",
		},
		"unsupported scheme": {
			main:    "includes:\n  - from_url: {url: 'ftp://example.com/x.yaml'}\n",
			wantErr: "only http and https",
		},
		"both sources set": {
			main:    "includes:\n  - from_file: {path: a}\n    from_url: {url: b}\n",
			wantErr: "set only one of",
		},
		"no source set": {
			main:    "includes:\n  - {}\n",
			wantErr: "one of from_file or from_url is required",
		},
		"empty path": {
			main:    "includes:\n  - from_file: {path: ''}\n",
			wantErr: "from_file.path is required",
		},
		"empty url": {
			main:    "includes:\n  - from_url: {url: ''}\n",
			wantErr: "from_url.url is required",
		},
		"unknown field": {
			main:    "includes:\n  - from_file: {path: a, nope: b}\n",
			wantErr: "field nope not found",
		},
		"fragment is not a mapping": {
			files:   map[string]string{"a.yaml": "- 1\n"},
			main:    "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n",
			wantErr: "top level must be a mapping",
		},
		"fragment is invalid yaml": {
			files:   map[string]string{"a.yaml": "a: [\n"},
			main:    "includes:\n  - from_file: {path: '{{dir}}/a.yaml'}\n",
			wantErr: "a.yaml",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.ToSlash(t.TempDir())
			mux := http.NewServeMux()
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)
			expand := strings.NewReplacer("{{dir}}", dir, "{{url}}", srv.URL).Replace

			for path, body := range tc.served {
				mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
					if strings.Contains(tc.main, "x-token") && r.Header.Get("x-token") != "s3cret" {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					_, _ = w.Write([]byte(expand(body)))
				})
			}
			for path, body := range tc.files {
				require.NoError(t, os.WriteFile(filepath.Join(dir, path), []byte(expand(body)), 0o600))
			}

			got, err := Resolver{Client: srv.Client(), GitHubRawBase: srv.URL}.Resolve([]byte(expand(tc.main)))
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			requireSameYAML(t, expand(tc.want), string(got))
		})
	}
}

func TestResolveRelativePathUsesWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "config"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config", "a.yaml"), []byte("dist: rel\n"), 0o600))
	t.Chdir(dir)

	got, err := Resolve([]byte("includes:\n  - from_file: {path: ./config/a.yaml}\n"))
	require.NoError(t, err)
	requireSameYAML(t, "includes:\n  - from_file: {path: ./config/a.yaml}\ndist: rel\n", string(got))
}

func TestResolveWithoutIncludesIsUnchanged(t *testing.T) {
	for _, in := range []string{
		"",
		"# just a comment\n",
		"project_name:   spaced   # comment\nx: &a 1\ny: *a\n",
		"- not a mapping\n",
	} {
		got, err := Resolve([]byte(in))
		require.NoError(t, err)
		require.Equal(t, in, string(got))
	}
}

func TestResolveKeepsScalarsVerbatim(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.yaml")
	require.NoError(t, os.WriteFile(path, []byte("metadata:\n  mod_timestamp: 2006-01-02\nversion: 0x2\n"), 0o600))

	got, err := Resolve([]byte("includes:\n  - from_file: {path: '" + filepath.ToSlash(path) + "'}\n"))
	require.NoError(t, err)
	require.Contains(t, string(got), "mod_timestamp: 2006-01-02\n")
	require.Contains(t, string(got), "version: 0x2\n")
}

func requireSameYAML(t *testing.T, want, got string) {
	t.Helper()
	var w, g any
	require.NoError(t, yaml.Unmarshal([]byte(want), &w))
	require.NoError(t, yaml.Unmarshal([]byte(got), &g), got)
	require.Equal(t, w, g, got)
}
