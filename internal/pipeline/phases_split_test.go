package pipeline

import (
	"fmt"
	"slices"
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/pipe/archive"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/before"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/build"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/changelog"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/checksums"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/metadata"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/nfpm"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/partial"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/publish"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/sign"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/sourcearchive"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func typeOf(p Piper) string { return fmt.Sprintf("%T", p) }

func TestSplitPhases(t *testing.T) {
	split := types(SplitPipeline)
	merge := types(MergePipeline)

	require.Equal(t, types(BuildPipeline), types(Pipeline)[:len(BuildPipeline)],
		"Pipeline must start with BuildPipeline for the split phases to be right")

	// every pipe between the build and publishing runs exactly once: in
	// the splits or in the merge.
	for _, p := range types(afterBuild()) {
		inSplit := slices.Contains(split, p)
		inMerge := slices.Contains(merge, p)
		assert.NotEqual(t, inSplit, inMerge, "%s: in split=%v, in merge=%v", p, inSplit, inMerge)
	}

	// the splits build and package...
	for _, p := range []Piper{before.Pipe{}, build.Pipe{}, archive.Pipe{}, nfpm.Pipe{}} {
		require.Contains(t, split, typeOf(p))
		require.NotContains(t, merge, typeOf(p))
	}
	// ...the merge does what needs every artifact...
	for _, p := range []Piper{changelog.Pipe{}, sourcearchive.Pipe{}, checksums.Pipe{}, sign.Pipe{}} {
		require.Contains(t, merge, typeOf(p))
		require.NotContains(t, split, typeOf(p))
	}
	// ...and neither publishes.
	require.NotContains(t, split, typeOf(publish.Pipe{}))
	require.NotContains(t, merge, typeOf(publish.Pipe{}))

	// the split's dist directory is chosen right after the split itself,
	// before anything writes to dist.
	i := slices.Index(split, typeOf(partial.Pipe{}))
	require.Equal(t, typeOf(partial.SplitDist{}), split[i+1])
	require.Equal(t, typeOf(metadata.ArtifactsPipe{}), split[len(split)-1])
}

func TestInsertAfterMissing(t *testing.T) {
	require.Panics(t, func() {
		insertAfter([]Piper{build.Pipe{}}, partial.Pipe{}, partial.SplitDist{})
	})
}
