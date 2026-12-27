package release

import (
	"github.com/goreleaser/goreleaser/v2/internal/monorepo"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
)

// defaultNameTemplate names a release after its tag. A monorepo subproject's
// .Tag has its prefix dropped, so several subprojects can share a version; the
// project name keeps their releases apart.
func defaultNameTemplate(ctx *context.Context) string {
	if monorepo.Prefix(ctx) != "" {
		return "{{ .ProjectName }} {{ .Tag }}"
	}
	return "{{.Tag}}"
}
