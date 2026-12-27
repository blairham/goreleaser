package cmd

import (
	"github.com/goreleaser/goreleaser/v2/internal/pipeline"
	"github.com/spf13/cobra"
)

type continueCmd struct {
	cmd  *cobra.Command
	opts resumeOpts
}

func newContinueCmd() *continueCmd {
	root := &continueCmd{}
	cmd := &cobra.Command{
		Use:               "continue",
		Short:             "Publishes and announces a prepared release",
		Long:              "Finish a release prepared by `goreleaser release --prepare`: the same as `goreleaser publish` followed by `goreleaser announce`.",
		SilenceUsage:      true,
		SilenceErrors:     true,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return resumeRelease(
				cmd.Context(),
				"continue",
				root.opts,
				withMerge(root.opts, pipeline.PublishPipeline, pipeline.AnnouncePipeline)...,
			)
		},
	}
	root.opts.register(cmd)
	root.cmd = cmd
	return root
}
