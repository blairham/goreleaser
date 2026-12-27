package cmd

import (
	"fmt"

	"github.com/caarlos0/log"
	"github.com/goreleaser/goreleaser/v2/internal/pipeline"
	"github.com/goreleaser/goreleaser/v2/internal/state"
)

// load reads the release state the command works on: the prepared release
// in dist, or with --merge, the combination of the splits under it.
func (o resumeOpts) load(dist string) (*state.File, error) {
	if !o.merge {
		f, err := state.Read(dist)
		if err != nil {
			return nil, fmt.Errorf("%w: run `goreleaser release --prepare` first", err)
		}
		return f, nil
	}

	if o.reuseMerged {
		if f, err := state.Read(dist); err == nil && f.Merged {
			log.WithField("path", state.Path(dist)).Info("using the merged release state")
			return f, nil
		}
	}

	splits, err := state.Splits(dist)
	if err != nil {
		return nil, fmt.Errorf("%w: run `goreleaser release --split` on each machine first", err)
	}
	for _, s := range splits {
		log.WithField("split", s.Split).
			WithField("artifacts", len(s.Artifacts)).
			Info("merging split")
	}
	return state.Merge(splits)
}

// withMerge puts the merge phase in front of phases when --merge is set:
// the splits only built and packaged, so the rest of the preparation is
// done once, on everything they made.
func withMerge(opts resumeOpts, phases ...[]pipeline.Piper) [][]pipeline.Piper {
	if !opts.merge {
		return phases
	}
	return append([][]pipeline.Piper{pipeline.MergePipeline}, phases...)
}
