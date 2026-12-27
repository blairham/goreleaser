package cmd

import (
	"github.com/goreleaser/goreleaser/v2/internal/pipeline"
	"github.com/spf13/cobra"
)

type announceCmd struct {
	cmd  *cobra.Command
	opts resumeOpts
}

func newAnnounceCmd() *announceCmd {
	root := &announceCmd{}
	cmd := &cobra.Command{
		Use:               "announce",
		Short:             "Announces a published release",
		Long:              "Announce a release prepared by `goreleaser release --prepare` and published by `goreleaser publish`, using the state saved in the dist directory.",
		SilenceUsage:      true,
		SilenceErrors:     true,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root.opts.reuseMerged = true
			return resumeRelease(cmd.Context(), "announce", root.opts, pipeline.AnnouncePipeline)
		},
	}
	root.opts.register(cmd)
	root.cmd = cmd
	return root
}
