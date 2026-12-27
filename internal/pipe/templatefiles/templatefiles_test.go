package templatefiles

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/artifact"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/archive"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/checksums"
	"github.com/goreleaser/goreleaser/v2/internal/testctx"
	"github.com/goreleaser/goreleaser/v2/internal/testlib"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
	"github.com/stretchr/testify/require"
)

const installTemplate = `#!/bin/sh
# {{ .ProjectName }} {{ .Version }} ({{ .Tag }})
echo "installing {{ .ProjectName }} from {{ .Env.MIRROR }}"
`

// setup writes src into a temp folder and returns a context whose dist is
// inside that folder, plus the folder.
func setup(t *testing.T, src string, files ...config.TemplateFile) (*context.Context, string) {
	t.Helper()
	folder := t.TempDir()
	if src != "" {
		require.NoError(t, os.WriteFile(filepath.Join(folder, "install.sh.tpl"), []byte(src), 0o644))
	}
	for i := range files {
		if files[i].Src != "" && !filepath.IsAbs(files[i].Src) {
			files[i].Src = filepath.Join(folder, files[i].Src)
		}
	}
	dist := filepath.Join(folder, "dist")
	require.NoError(t, os.Mkdir(dist, 0o755))
	ctx := testctx.WrapWithCfg(t.Context(),
		config.Project{
			ProjectName:   "mytool",
			Dist:          dist,
			Env:           []string{"MIRROR=https://example.com/dl"},
			TemplateFiles: files,
		},
		testctx.WithVersion("1.2.3"),
		testctx.WithCurrentTag("v1.2.3"),
	)
	require.NoError(t, Pipe{}.Default(ctx))
	return ctx, folder
}

func TestString(t *testing.T) {
	require.NotEmpty(t, Pipe{}.String())
}

func TestSkip(t *testing.T) {
	t.Run("no entries", func(t *testing.T) {
		require.True(t, Pipe{}.Skip(testctx.Wrap(t.Context())))
	})
	t.Run("with entries", func(t *testing.T) {
		ctx := testctx.WrapWithCfg(t.Context(), config.Project{
			TemplateFiles: []config.TemplateFile{{Src: "a", Dst: "b"}},
		})
		require.False(t, Pipe{}.Skip(ctx))
	})
}

func TestDefault(t *testing.T) {
	ctx := testctx.WrapWithCfg(t.Context(), config.Project{
		TemplateFiles: []config.TemplateFile{
			{Src: "a", Dst: "b"},
			{ID: "custom", Src: "a", Dst: "b", Mode: 0o755},
		},
	})
	require.NoError(t, Pipe{}.Default(ctx))
	require.Equal(t, "default", ctx.Config.TemplateFiles[0].ID)
	require.Equal(t, os.FileMode(0o644), ctx.Config.TemplateFiles[0].Mode)
	require.Equal(t, "custom", ctx.Config.TemplateFiles[1].ID)
	require.Equal(t, os.FileMode(0o755), ctx.Config.TemplateFiles[1].Mode)
}

func TestRun(t *testing.T) {
	ctx, _ := setup(t, installTemplate, config.TemplateFile{
		ID:   "installer",
		Src:  "install.sh.tpl",
		Dst:  "scripts/{{ .ProjectName }}_{{ .Version }}_install.sh",
		Mode: 0o755,
	})
	require.NoError(t, Pipe{}.Run(ctx))

	path := filepath.Join(ctx.Config.Dist, "scripts", "mytool_1.2.3_install.sh")
	bts, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, `#!/bin/sh
# mytool 1.2.3 (v1.2.3)
echo "installing mytool from https://example.com/dl"
`, string(bts))

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o755), info.Mode().Perm())
	}

	arts := ctx.Artifacts.Filter(artifact.ByType(artifact.TemplatedFile)).List()
	require.Len(t, arts, 1)
	require.Equal(t, "mytool_1.2.3_install.sh", arts[0].Name)
	require.Equal(t, filepath.ToSlash(path), arts[0].Path)
	require.Equal(t, "installer", artifact.ExtraOr(*arts[0], artifact.ExtraID, ""))
}

func TestRunDefaultMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not meaningful on windows")
	}
	ctx, _ := setup(t, "{{ .ProjectName }}", config.TemplateFile{
		Src: "install.sh.tpl",
		Dst: "plain.txt",
	})
	require.NoError(t, Pipe{}.Run(ctx))
	info, err := os.Stat(filepath.Join(ctx.Config.Dist, "plain.txt"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o644), info.Mode().Perm())
}

func TestRunTemplatedSrc(t *testing.T) {
	ctx, folder := setup(t, "hello {{ .ProjectName }}")
	ctx.Config.TemplateFiles = []config.TemplateFile{{
		Src: filepath.Join(folder, "{{ .Env.TPL }}"),
		Dst: "out.txt",
	}}
	ctx.Env["TPL"] = "install.sh.tpl"
	require.NoError(t, Pipe{}.Default(ctx))
	require.NoError(t, Pipe{}.Run(ctx))
	bts, err := os.ReadFile(filepath.Join(ctx.Config.Dist, "out.txt"))
	require.NoError(t, err)
	require.Equal(t, "hello mytool", string(bts))
}

func TestRunIgnoresEmpty(t *testing.T) {
	ctx, _ := setup(t, installTemplate,
		config.TemplateFile{Src: "install.sh.tpl", Dst: ""},
		config.TemplateFile{Src: "", Dst: "out.sh"},
		config.TemplateFile{Src: "install.sh.tpl", Dst: "{{ .Env.NOPE }}"},
	)
	ctx.Env["NOPE"] = ""
	require.NoError(t, Pipe{}.Run(ctx))
	require.Empty(t, ctx.Artifacts.List())
	entries, err := os.ReadDir(ctx.Config.Dist)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestRunErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		file    config.TemplateFile
		want    string
	}{
		"bad content template": {
			content: "{{ .Nope }",
			file:    config.TemplateFile{ID: "broken", Src: "install.sh.tpl", Dst: "out.sh"},
			want:    `template file "broken": rendering `,
		},
		"missing field in content": {
			content: "{{ .Env.DOES_NOT_EXIST }}",
			file:    config.TemplateFile{ID: "broken", Src: "install.sh.tpl", Dst: "out.sh"},
			want:    "DOES_NOT_EXIST",
		},
		"bad dst template": {
			content: "x",
			file:    config.TemplateFile{ID: "broken", Src: "install.sh.tpl", Dst: "{{ .Nope }"},
			want:    `template file "broken": dst: `,
		},
		"bad src template": {
			content: "x",
			file:    config.TemplateFile{ID: "broken", Src: "{{ .Nope }", Dst: "out.sh"},
			want:    `template file "broken": src: `,
		},
		"missing src": {
			content: "x",
			file:    config.TemplateFile{ID: "broken", Src: "missing.tpl", Dst: "out.sh"},
			want:    `template file "broken": open `,
		},
		"dst escapes dist": {
			content: "x",
			file:    config.TemplateFile{ID: "broken", Src: "install.sh.tpl", Dst: "../escape.sh"},
			want:    "must be a relative path inside the dist directory",
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, _ := setup(t, tc.content, tc.file)
			err := Pipe{}.Run(ctx)
			require.ErrorContains(t, err, tc.want)
			require.Empty(t, ctx.Artifacts.List())
		})
	}
}

func TestUploadableAndChecksummed(t *testing.T) {
	require.Contains(t, artifact.ReleaseUploadableTypes(), artifact.TemplatedFile)

	ctx, _ := setup(t, installTemplate, config.TemplateFile{
		Src: "install.sh.tpl",
		Dst: "install.sh",
	})
	require.NoError(t, Pipe{}.Run(ctx))
	require.NoError(t, checksums.Pipe{}.Default(ctx))
	ctx.Config.Checksum.NameTemplate = "checksums.txt"
	require.NoError(t, checksums.Pipe{}.Run(ctx))
	bts, err := os.ReadFile(filepath.Join(ctx.Config.Dist, "checksums.txt"))
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(strings.TrimSpace(string(bts)), "  install.sh"), string(bts))
}

func TestArchiveInclusion(t *testing.T) {
	ctx, folder := setup(t, installTemplate, config.TemplateFile{
		Src:  "install.sh.tpl",
		Dst:  "install.sh",
		Mode: 0o755,
	})
	t.Chdir(folder)
	bin := filepath.Join(folder, "mytool")
	require.NoError(t, os.WriteFile(bin, []byte("binary"), 0o755))
	ctx.Artifacts.Add(&artifact.Artifact{
		Goos:   "linux",
		Goarch: "amd64",
		Name:   "mytool",
		Path:   bin,
		Type:   artifact.Binary,
		Extra: map[string]any{
			artifact.ExtraBinary: "mytool",
			artifact.ExtraID:     "default",
		},
	})
	ctx.Config.Archives = []config.Archive{{
		Formats: []string{"tar.gz"},
		// Reference the rendered file the way a config would: relative to
		// the project root, through dist.
		Files: []config.File{{
			Source:      "dist/install.sh",
			Destination: "install.sh",
		}},
	}}
	require.NoError(t, archive.Pipe{}.Default(ctx))

	require.NoError(t, Pipe{}.Run(ctx))
	require.NoError(t, archive.Pipe{}.Run(ctx))

	archives := ctx.Artifacts.Filter(artifact.ByType(artifact.UploadableArchive)).List()
	require.Len(t, archives, 1)
	require.ElementsMatch(t,
		[]string{"mytool", "install.sh"},
		testlib.LsArchive(t, archives[0].Path, "tar.gz"),
	)
	require.Contains(t,
		string(testlib.GetFileFromArchive(t, archives[0].Path, "tar.gz", "install.sh")),
		`echo "installing mytool from https://example.com/dl"`,
	)
}
