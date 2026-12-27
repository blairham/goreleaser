package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPartial(t *testing.T) {
	cfg, err := LoadReader(strings.NewReader("version: 2\npartial:\n  by: target\n"))
	require.NoError(t, err)
	require.Equal(t, "target", cfg.Partial.By)

	cfg, err = LoadReader(strings.NewReader("version: 2\n"))
	require.NoError(t, err)
	require.Empty(t, cfg.Partial.By, "unset means goos, decided by release --split")

	_, err = LoadReader(strings.NewReader("version: 2\npartial:\n  bye: goos\n"))
	require.Error(t, err)
}
