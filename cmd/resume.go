package cmd

import (
	stdctx "context"
	"fmt"
	"runtime"
	"time"

	"github.com/caarlos0/log"
	"github.com/goreleaser/goreleaser/v2/internal/logext"
	"github.com/goreleaser/goreleaser/v2/internal/middleware/errhandler"
	"github.com/goreleaser/goreleaser/v2/internal/middleware/logging"
	"github.com/goreleaser/goreleaser/v2/internal/middleware/skip"
	"github.com/goreleaser/goreleaser/v2/internal/pipe/checksums"
	"github.com/goreleaser/goreleaser/v2/internal/pipeline"
	"github.com/goreleaser/goreleaser/v2/internal/skips"
	"github.com/goreleaser/goreleaser/v2/internal/state"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
	"github.com/spf13/cobra"
)

// resumeOpts are the options shared by publish, announce and continue: the
// commands that pick up a release prepared by `goreleaser release --prepare`.
type resumeOpts struct {
	config      string
	dist        string
	failFast    bool
	parallelism int
	timeout     time.Duration
	skips       []string

	// merge combines the splits written by `goreleaser release --split`
	// instead of reading one prepared release; see merge.go.
	merge bool
	// reuseMerged lets --merge read the state a previous --merge run
	// wrote, rather than merging the splits again (announce only needs
	// what publish left behind).
	reuseMerged bool
}

func (o *resumeOpts) register(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&o.config, "config", "f", "", "Configuration file, only read to find the dist directory")
	_ = cmd.MarkFlagFilename("config", "yaml", "yml")
	cmd.Flags().StringVar(&o.dist, "dist", "", "Directory holding the prepared release (default: the configuration's dist, or ./dist)")
	_ = cmd.MarkFlagDirname("dist")
	cmd.Flags().BoolVar(&o.failFast, "fail-fast", false, "Whether to abort the release publishing on the first error")
	cmd.Flags().IntVarP(&o.parallelism, "parallelism", "p", 0, "Amount tasks to run concurrently (default: number of CPUs)")
	_ = cmd.RegisterFlagCompletionFunc("parallelism", cobra.NoFileCompletions)
	cmd.Flags().DurationVar(&o.timeout, "timeout", time.Hour, "Timeout to the entire process")
	_ = cmd.RegisterFlagCompletionFunc("timeout", cobra.NoFileCompletions)
	cmd.Flags().StringSliceVar(
		&o.skips,
		"skip",
		nil,
		fmt.Sprintf("Skip the given options (valid options are %s)", skips.Release.String()),
	)
	_ = cmd.RegisterFlagCompletionFunc("skip", func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return skips.Release.Complete(toComplete), cobra.ShellCompDirectiveDefault
	})
	cmd.Flags().BoolVar(&o.merge, "merge", false, "Combine the splits built by 'goreleaser release --split', found in the subdirectories of the dist directory")
}

// distDir finds the directory holding the prepared release.
func (o resumeOpts) distDir() (string, error) {
	if o.dist != "" {
		return o.dist, nil
	}
	cfg, err := loadConfig(false, o.config)
	if err != nil {
		return "", err
	}
	if cfg.Dist != "" {
		return cfg.Dist, nil
	}
	return "dist", nil
}

// resumeRelease loads the release state saved in the dist directory and
// runs the given phases on it, then saves the state again, so publish can
// hand the release URL to a later announce.
func resumeRelease(parent stdctx.Context, verb string, opts resumeOpts, phases ...[]pipeline.Piper) error {
	start := time.Now()
	log.Infof(boldStyle.Render("starting " + verb))

	dist, err := opts.distDir()
	if err != nil {
		return decorateWithCtxErr(parent, err, verb, after(start))
	}
	saved, err := opts.load(dist)
	if err != nil {
		return decorateWithCtxErr(parent, err, verb, after(start))
	}
	cfg, err := saved.Project()
	if err != nil {
		return decorateWithCtxErr(parent, err, verb, after(start))
	}

	ctx, cancel := context.WrapWithTimeout(parent, cfg, opts.timeout)
	defer cancel()

	saved.Restore(ctx, dist)
	if err := setupResumeContext(ctx, opts); err != nil {
		return decorateWithCtxErr(ctx, err, verb, after(start))
	}

	pipes := append([]pipeline.Piper{}, pipeline.ResumePipeline...)
	for _, phase := range phases {
		pipes = append(pipes, phase...)
	}
	if err := runPipes(ctx, pipes); err != nil {
		return decorateWithCtxErr(ctx, err, verb, after(start))
	}

	// Save what this run learned (the release URL, mostly), but keep the
	// skips the release was prepared with: --skip on this command only
	// applies to this command.
	next, err := state.Capture(ctx)
	if err != nil {
		return decorateWithCtxErr(ctx, err, verb, after(start))
	}
	next.Skips = saved.Skips
	next.Merged = saved.Merged
	if err := next.WriteTo(dist); err != nil {
		return decorateWithCtxErr(ctx, err, verb, after(start))
	}

	log.Infof(boldStyle.Render(fmt.Sprintf("%s succeeded after %s", verb, after(start))))
	return nil
}

func setupResumeContext(ctx *context.Context, opts resumeOpts) error {
	ctx.Action = context.ActionRelease
	ctx.Parallelism = runtime.GOMAXPROCS(0)
	if opts.parallelism > 0 {
		ctx.Parallelism = opts.parallelism
	}
	ctx.FailFast = opts.failFast
	if err := skips.SetRelease(ctx, opts.skips...); err != nil {
		return err
	}
	if skips.Any(ctx, skips.Publish) {
		// as in `goreleaser release`: nothing published, nothing to announce.
		skips.Set(ctx, skips.Announce)
	}
	if skips.Any(ctx, skips.Release...) {
		log.Warnf(logext.Warning("skipping %s..."), skips.String(ctx))
	}
	// checksum files must be rewritten if a publisher adds an artifact.
	return checksums.Reattach(ctx)
}

func runPipes(ctx *context.Context, pipes []pipeline.Piper) error {
	for _, pipe := range pipes {
		if err := skip.Maybe(
			pipe,
			logging.Log(
				pipe.String(),
				errhandler.Handle(pipe.Run),
			),
		)(ctx); err != nil {
			return err
		}
	}
	return nil
}
