package cmd

import (
	"github.com/caarlos0/log"
	"github.com/goreleaser/goreleaser/v2/internal/pipeline"
	"github.com/goreleaser/goreleaser/v2/internal/state"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
	"github.com/spf13/cobra"
)

// The release command's --prepare flag lives here rather than in
// release.go, to keep this fork's diff to that file small.

func registerPrepareFlags(cmd *cobra.Command, opts *releaseOpts) {
	cmd.Flags().BoolVar(
		&opts.prepare,
		"prepare",
		false,
		"Do everything up to publishing, then save the release state to the dist directory, to be finished by 'goreleaser publish', 'announce' or 'continue'",
	)
}

// releasePipeline returns the pipes the release command runs.
func releasePipeline(opts releaseOpts) []pipeline.Piper {
	if opts.prepare {
		return pipeline.PreparePipeline
	}
	return pipeline.Pipeline
}

// saveReleaseState writes the release state when the release was only
// prepared.
func saveReleaseState(ctx *context.Context, opts releaseOpts) error {
	if !opts.prepare {
		return nil
	}
	if err := state.Write(ctx); err != nil {
		return err
	}
	log.WithField("path", state.Path(ctx.Config.Dist)).
		Info("release prepared, run 'goreleaser publish' or 'goreleaser continue' to finish it")
	return nil
}
