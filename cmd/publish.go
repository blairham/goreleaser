package cmd

import (
	"github.com/goreleaser/goreleaser/v2/internal/pipeline"
	"github.com/spf13/cobra"
)

type publishCmd struct {
	cmd  *cobra.Command
	opts resumeOpts
}

func newPublishCmd() *publishCmd {
	root := &publishCmd{}
	cmd := &cobra.Command{
		Use:               "publish",
		Short:             "Publishes a prepared release",
		Long:              "Publish the release prepared by `goreleaser release --prepare`: upload the artifacts, push the images and update package managers, using the state saved in the dist directory. Nothing is built again.",
		SilenceUsage:      true,
		SilenceErrors:     true,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return resumeRelease(cmd.Context(), "publish", root.opts, withMerge(root.opts, pipeline.PublishPipeline)...)
		},
	}
	root.opts.register(cmd)
	root.cmd = cmd
	return root
}
