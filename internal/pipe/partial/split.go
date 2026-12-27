package partial

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/caarlos0/log"
	builders "github.com/goreleaser/goreleaser/v2/pkg/build"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
)

// How `goreleaser release --split` divides the work, see
// [context.Context.PartialBy] and config.Partial.
const (
	ByGoos   = "goos"
	ByTarget = "target"
)

// exactTarget makes a split build only PartialTarget: TARGET names one
// target, and wins over splitting by goos.
func exactTarget(ctx *context.Context) {
	if ctx.PartialBy == ByGoos {
		ctx.PartialBy = ByTarget
	}
}

// splitByGoos sets PartialTarget to the OS to build when splitting by goos,
// and reports whether it did.
func splitByGoos(ctx *context.Context) bool {
	if ctx.PartialBy != ByGoos {
		return false
	}
	ctx.PartialTarget = cmp.Or(os.Getenv("GGOOS"), os.Getenv("GOOS"), runtime.GOOS)
	return true
}

// SplitDist moves the dist directory of a split release to a subdirectory
// named after the split, so the dist directories of every split can be
// gathered side by side under one dist directory for the merge.
//
// It runs right after [Pipe], which picks the split, and before anything
// writes to dist.
type SplitDist struct{}

func (SplitDist) String() string                 { return "split dist directory" }
func (SplitDist) Skip(ctx *context.Context) bool { return ctx.PartialBy == "" }

func (SplitDist) Run(ctx *context.Context) error {
	name := ctx.PartialTarget
	if ctx.PartialBy == ByTarget {
		// name the split after the target it builds, whether it was
		// picked from GOOS/GOARCH (linux_amd64) or given in full by
		// TARGET (linux_amd64_v1), so both spellings collide visibly.
		for _, b := range ctx.Config.Builds {
			if fixer, ok := builders.For(b.Builder).(builders.TargetFixer); ok {
				name = fixer.FixTarget(name)
				break
			}
		}
	}
	ctx.Config.Dist = filepath.Join(ctx.Config.Dist, SplitName(name))
	log.WithField("dist", ctx.Config.Dist).Info("building one split")
	return nil
}

// SplitName returns the name of a split's directory for the given target or
// goos.
func SplitName(target string) string {
	return strings.NewReplacer("/", "_", "\\", "_", ":", "_").Replace(target)
}
