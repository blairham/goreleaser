// Package monorepo holds the helpers shared by the pipes that need to know
// whether the project is one subproject of a larger repository, released from
// tags that carry a prefix, e.g. "cluster/v1.2.0".
package monorepo

import (
	"strings"

	"github.com/goreleaser/goreleaser/v2/pkg/context"
)

// Prefix returns the configured tag prefix, or "" when the project is not a
// monorepo subproject.
func Prefix(ctx *context.Context) string {
	return ctx.Config.Monorepo.TagPrefix
}

// Dir returns the configured subproject directory, or "".
func Dir(ctx *context.Context) string {
	return ctx.Config.Monorepo.Dir
}

// Strip removes the tag prefix from the given tag. Tags without the prefix,
// and every tag when no prefix is configured, are returned unchanged.
func Strip(ctx *context.Context, tag string) string {
	return strings.TrimPrefix(tag, Prefix(ctx))
}

// Pattern returns the glob matching every tag of this subproject, for git's
// --match and --list flags, or "" when no prefix is configured.
func Pattern(ctx *context.Context) string {
	if p := Prefix(ctx); p != "" {
		return p + "*"
	}
	return ""
}
