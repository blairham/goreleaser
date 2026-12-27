package pipeline

import (
	"fmt"

	"github.com/goreleaser/goreleaser/v2/internal/pipe/announce"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/env"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/metadata"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/publish"
)

// The phases below cut [Pipeline] in two, so a release can be prepared in
// one process and published in another (`goreleaser release --prepare`,
// then `goreleaser publish`/`announce`/`continue`).
//
// They are derived from [Pipeline] rather than listed again, so a pipe added
// to it upstream lands in the right phase without anyone touching this file:
// everything before publishing is preparation. TestPhases fails if the tail
// of [Pipeline] stops being publish, artifacts metadata, announce.

// PreparePipeline is what `goreleaser release --prepare` runs: everything
// [Pipeline] does before publishing, then it writes artifacts.json.
//
//nolint:gochecknoglobals
var PreparePipeline = append(
	upTo(Pipeline, publish.Pipe{}),
	metadata.ArtifactsPipe{},
)

// ResumePipeline is what a process that loads a saved release state runs
// before anything else. The state does not hold the environment or the SCM
// token, so they are read again here.
//
//nolint:gochecknoglobals
var ResumePipeline = []Piper{
	env.Pipe{},
}

// PublishPipeline is what `goreleaser publish` runs on a prepared release.
//
//nolint:gochecknoglobals
var PublishPipeline = []Piper{
	publish.New(),
	metadata.ArtifactsPipe{},
}

// AnnouncePipeline is what `goreleaser announce` runs on a published
// release.
//
//nolint:gochecknoglobals
var AnnouncePipeline = []Piper{
	announce.Pipe{},
}

// upTo returns the pipes in p before the first one of the same type as
// stop.
func upTo(p []Piper, stop Piper) []Piper {
	want := fmt.Sprintf("%T", stop)
	for i, pipe := range p {
		if fmt.Sprintf("%T", pipe) == want {
			return append([]Piper{}, p[:i]...)
		}
	}
	panic(fmt.Sprintf("pipeline: %s is not in the pipeline", want))
}
