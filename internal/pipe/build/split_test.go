package build

import (
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/testctx"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
	"github.com/stretchr/testify/require"
)

func TestFilterSplit(t *testing.T) {
	build := config.Build{Builder: "go", Targets: filterTestTargets}
	split := func(by, target string) *context.Context {
		return testctx.Wrap(t.Context(), func(ctx *context.Context) {
			ctx.Partial = true
			ctx.PartialBy = by
			ctx.PartialTarget = target
		})
	}

	t.Run("by goos", func(t *testing.T) {
		require.Equal(t, []string{
			"darwin_amd64_v1",
			"darwin_amd64_v2",
			"darwin_arm64",
			"darwin_arm_7",
		}, Targets(split("goos", "darwin"), build))
		require.Equal(t, []string{
			"linux_amd64_v1",
			"linux_arm64",
			"linux_riscv64",
		}, Targets(split("goos", "linux"), build))
		require.Empty(t, Targets(split("goos", "windows"), build))
	})

	t.Run("by target", func(t *testing.T) {
		require.Equal(t, []string{"darwin_amd64_v2"}, Targets(split("target", "darwin_amd64_v2"), build))
		require.Equal(t, []string{"linux_amd64_v1"}, Targets(split("target", "linux_amd64"), build))
	})

	t.Run("single target is still exact", func(t *testing.T) {
		// what `goreleaser build --single-target` does: no PartialBy.
		require.Equal(t, []string{"darwin_amd64_v2"}, Targets(split("", "darwin_amd64_v2"), build))
		require.Empty(t, Targets(split("", "darwin"), build))
	})

	t.Run("not partial", func(t *testing.T) {
		require.Equal(t, filterTestTargets, Targets(testctx.Wrap(t.Context()), build))
	})
}
