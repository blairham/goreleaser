package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadReaderIncludes(t *testing.T) {
	dir := t.TempDir()
	shared := filepath.Join(dir, "shared.yaml")
	require.NoError(t, os.WriteFile(shared, []byte(`
project_name: shared
nfpms:
  - homepage: https://example.com
    formats: [deb]
`), 0o600))

	conf := `
version: 2
includes:
  - from_file:
      path: '` + filepath.ToSlash(shared) + `'
project_name: main
`
	prop, err := LoadReader(strings.NewReader(conf))
	require.NoError(t, err)
	require.Equal(t, "main", prop.ProjectName)
	require.Len(t, prop.NFPMs, 1)
	require.Equal(t, "https://example.com", prop.NFPMs[0].Homepage)
	require.Len(t, prop.Includes, 1)
	require.Equal(t, filepath.ToSlash(shared), prop.Includes[0].FromFile.Path)
}

func TestLoadReaderIncludesUnknownKeyInFragment(t *testing.T) {
	dir := t.TempDir()
	shared := filepath.Join(dir, "shared.yaml")
	require.NoError(t, os.WriteFile(shared, []byte("not_a_goreleaser_key: true\n"), 0o600))

	_, err := LoadReader(strings.NewReader("version: 2\nincludes:\n  - from_file: {path: '" + filepath.ToSlash(shared) + "'}\n"))
	require.ErrorContains(t, err, "not_a_goreleaser_key")
}
