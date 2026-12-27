package pipeline

import (
	"fmt"
	"slices"

	"github.com/goreleaser/goreleaser/v2/internal/pipe/archive"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/bottle"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/effectiveconfig"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/flatpak"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/makeself"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/metadata"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/nfpm"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/partial"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/publish"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/snapcraft"
)

// A split release (`goreleaser release --split`, then `--merge`) cuts the
// preparation phase once more: each split machine builds its own targets
// and packages them, and the merge does everything that needs all the
// artifacts at once.
//
// Like the phases in phases.go, the merge phase is derived from [Pipeline]:
// only the per-platform packaging is listed here, and every other pipe that
// runs after the build and before publishing belongs to the merge. A pipe
// added upstream therefore runs once, on the merged artifacts, which is the
// safe default.

// perSplit are the pipes after [BuildPipeline] that package one platform's
// binaries, so each split runs them on its own.
//
//nolint:gochecknoglobals
var perSplit = []Piper{
	archive.Pipe{},
	bottle.Archive{},
	nfpm.Pipe{},
	makeself.Pipe{},
	snapcraft.Pipe{},
	flatpak.Pipe{},
}

// SplitPipeline is what `goreleaser release --split` runs: the build
// pipeline, with the dist directory moved to the split's own
// subdirectory, then the per-platform packaging.
//
//nolint:gochecknoglobals
var SplitPipeline = slices.Concat(
	insertAfter(BuildPipeline, partial.Pipe{}, partial.SplitDist{}),
	filterPipes(afterBuild(), isPerSplit),
	[]Piper{metadata.ArtifactsPipe{}},
)

// MergePipeline is what `--merge` runs on the combined state of every
// split, before publishing: the pipes that need every artifact (changelog,
// source archive, SBOMs, checksums, signing, package manager manifests,
// container images, ...).
//
//nolint:gochecknoglobals
var MergePipeline = slices.Concat(
	[]Piper{
		// the merged dist directory gets its own metadata and config.
		metadata.MetaPipe{},
		effectiveconfig.Pipe{},
	},
	filterPipes(afterBuild(), func(p Piper) bool { return !isPerSplit(p) }),
	[]Piper{metadata.ArtifactsPipe{}},
)

// afterBuild returns the pipes of [Pipeline] after [BuildPipeline] and
// before publishing.
func afterBuild() []Piper {
	return upTo(Pipeline, publish.Pipe{})[len(BuildPipeline):]
}

func isPerSplit(p Piper) bool {
	return slices.ContainsFunc(perSplit, func(q Piper) bool { return sameType(p, q) })
}

func sameType(a, b Piper) bool {
	return fmt.Sprintf("%T", a) == fmt.Sprintf("%T", b)
}

func filterPipes(p []Piper, keep func(Piper) bool) []Piper {
	var out []Piper
	for _, pipe := range p {
		if keep(pipe) {
			out = append(out, pipe)
		}
	}
	return out
}

// insertAfter returns a copy of p with extra inserted right after the first
// pipe of the same type as after.
func insertAfter(p []Piper, after, extra Piper) []Piper {
	for i, pipe := range p {
		if sameType(pipe, after) {
			return slices.Concat(p[:i+1], []Piper{extra}, p[i+1:])
		}
	}
	panic(fmt.Sprintf("pipeline: %T is not in the pipeline", after))
}
