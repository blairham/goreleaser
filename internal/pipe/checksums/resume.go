package checksums

import (
	"os"
	"path/filepath"

	"github.com/caarlos0/log"
	"github.com/goreleaser/goreleaser/v2/internal/artifact"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
)

// Reattach gives checksum artifacts loaded from a saved release state their
// refresh function back.
//
// The refresh function is a closure, so it cannot be saved: without it, an
// artifact added after the checksums were written (by a publisher, say)
// would be missing from the checksums file uploaded with the release.
func Reattach(ctx *context.Context) error {
	return ctx.Artifacts.Filter(artifact.ByType(artifact.Checksum)).Visit(func(a *artifact.Artifact) error {
		if _, ok := a.Extra[artifact.ExtraRefresh]; ok {
			return nil
		}
		if a.Extra == nil {
			a.Extra = artifact.Extras{}
		}
		path := a.Path
		name := a.Name
		of := artifact.ExtraOr(*a, artifact.ExtraChecksumOf, "")
		if of == "" {
			a.Extra[artifact.ExtraRefresh] = func() error {
				log.WithField("file", name).Debug("refreshing checksums")
				return refreshAll(ctx, path)
			}
			return nil
		}
		a.Extra[artifact.ExtraRefresh] = func() error {
			// the saved path may point at the dist directory of another
			// machine, so match on the file name.
			target := ctx.Artifacts.Filter(func(b *artifact.Artifact) bool {
				return b.Type != artifact.Checksum &&
					filepath.Base(b.Path) == filepath.Base(filepath.FromSlash(of))
			}).List()
			if len(target) == 0 {
				// the checksummed artifact is gone: keep what was written.
				return nil
			}
			log.WithField("file", name).Debug("refreshing checksums")
			return writeOne(ctx, *target[0], path, os.O_TRUNC)
		}
		return nil
	})
}
