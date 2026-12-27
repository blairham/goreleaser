package cmd

import (
	"fmt"
	"path/filepath"

	"github.com/caarlos0/log"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/build"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/partial"
	"github.com/goreleaser/goreleaser/v2/internal/pipeline"
	"github.com/goreleaser/goreleaser/v2/internal/state"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
	"github.com/spf13/cobra"
)

// The release command's --prepare and --split flags live here rather than
// in release.go, to keep this fork's diff to that file small.

func registerPrepareFlags(cmd *cobra.Command, opts *releaseOpts) {
	cmd.Flags().BoolVar(
		&opts.prepare,
		"prepare",
		false,
		"Do everything up to publishing, then save the release state to the dist directory, to be finished by 'goreleaser publish', 'announce' or 'continue'",
	)
	cmd.Flags().BoolVar(
		&opts.split,
		"split",
		false,
		"Build and package only this machine's part of the release (see partial.by, GOOS, GOARCH and TARGET), to be combined by 'goreleaser continue --merge'",
	)
	cmd.MarkFlagsMutuallyExclusive("prepare", "split")
}

// releasePipeline returns the pipes the release command runs.
func releasePipeline(opts releaseOpts) []pipeline.Piper {
	switch {
	case opts.split:
		return append([]pipeline.Piper{splitSetup{}}, pipeline.SplitPipeline...)
	case opts.prepare:
		return pipeline.PreparePipeline
	default:
		return pipeline.Pipeline
	}
}

// saveReleaseState writes the release state when the release was only
// prepared, or is one split of a release.
func saveReleaseState(ctx *context.Context, opts releaseOpts) error {
	if !opts.prepare && !opts.split {
		return nil
	}
	f, err := state.Capture(ctx)
	if err != nil {
		return err
	}
	if opts.split {
		if err := describeSplit(ctx, f); err != nil {
			return err
		}
	}
	if err := f.WriteTo(ctx.Config.Dist); err != nil {
		return err
	}
	if opts.split {
		log.WithField("path", state.Path(ctx.Config.Dist)).
			Info("split built, gather every split's dist directory and run 'goreleaser continue --merge' to finish the release")
		return nil
	}
	log.WithField("path", state.Path(ctx.Config.Dist)).
		Info("release prepared, run 'goreleaser publish' or 'goreleaser continue' to finish it")
	return nil
}

// describeSplit records which split this was and what it built, so the
// merge can tell whether a split is missing.
func describeSplit(ctx *context.Context, f *state.File) error {
	f.Split = filepath.Base(ctx.Config.Dist) // named by partial.SplitDist
	f.SplitBy = ctx.PartialBy
	f.Targets = map[string][]string{}
	var total int
	for _, b := range ctx.Config.Builds {
		targets := build.Targets(ctx, b)
		total += len(targets)
		f.Targets[b.ID] = append(f.Targets[b.ID], targets...)
	}
	if total == 0 && len(ctx.Config.Builds) > 0 {
		return fmt.Errorf("split %q matches none of the build targets: check partial.by, GOOS, GOARCH and TARGET", f.Split)
	}
	return nil
}

// splitSetup runs first in a split release: it turns on partial builds
// before any pipe looks at them.
type splitSetup struct{}

func (splitSetup) String() string { return "" }

func (splitSetup) Run(ctx *context.Context) error {
	by := ctx.Config.Partial.By
	switch by {
	case "":
		by = partial.ByGoos
	case partial.ByGoos, partial.ByTarget:
	default:
		return fmt.Errorf("invalid partial.by %q: use %q or %q", by, partial.ByGoos, partial.ByTarget)
	}
	ctx.Partial = true
	ctx.PartialBy = by
	// a split never publishes, so it needs no token; the merge checks it.
	ctx.SkipTokenCheck = true
	return nil
}
