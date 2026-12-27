package pipeline

import (
	"fmt"
	"testing"

	"github.com/goreleaser/goreleaser/v2/internal/pipe/announce"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/build"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/changelog"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/checksums"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/metadata"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/publish"
	"github.com/stretchr/testify/require"
)

func types(p []Piper) []string {
	out := make([]string, 0, len(p))
	for _, pipe := range p {
		out = append(out, fmt.Sprintf("%T", pipe))
	}
	return out
}

func TestPhases(t *testing.T) {
	prepare := types(PreparePipeline)
	all := types(Pipeline)

	// preparing is the whole pipeline up to publishing, plus artifacts.json.
	n := len(prepare) - 1
	require.Equal(t, all[:n], prepare[:n])
	require.Equal(t, fmt.Sprintf("%T", metadata.ArtifactsPipe{}), prepare[n])

	// and the rest of the pipeline is publish, then announce: if this
	// fails, upstream moved a pipe after publishing, and the phases need
	// a look.
	require.Equal(t, append(types(PublishPipeline), types(AnnouncePipeline)...), all[n:])

	require.Contains(t, prepare, fmt.Sprintf("%T", build.Pipe{}))
	require.Contains(t, prepare, fmt.Sprintf("%T", changelog.Pipe{}))
	require.Contains(t, prepare, fmt.Sprintf("%T", checksums.Pipe{}))
	require.NotContains(t, prepare, fmt.Sprintf("%T", publish.Pipe{}))
	require.NotContains(t, prepare, fmt.Sprintf("%T", announce.Pipe{}))
}

func TestUpToMissing(t *testing.T) {
	require.Panics(t, func() {
		upTo(BuildPipeline, announce.Pipe{})
	})
}
