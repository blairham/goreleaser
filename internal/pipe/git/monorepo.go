package git

import (
	"errors"
	"fmt"

	"github.com/goreleaser/goreleaser/v2/internal/monorepo"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
)

// ErrNoPrefixedTag happens when monorepo.tag_prefix is set but no tag with
// that prefix can be found and no snapshot was requested.
type ErrNoPrefixedTag struct {
	prefix string
}

func (e ErrNoPrefixedTag) Error() string {
	return fmt.Sprintf("git doesn't contain any tags starting with %q (monorepo.tag_prefix) - either add one, e.g. %[1]sv0.1.0, or use --snapshot", e.prefix)
}

// ErrTagWithoutPrefix happens when a tag given through the environment does
// not carry the configured monorepo.tag_prefix.
type ErrTagWithoutPrefix struct {
	env, tag, prefix string
}

func (e ErrTagWithoutPrefix) Error() string {
	return fmt.Sprintf("%s is %q, which doesn't start with monorepo.tag_prefix %q", e.env, e.tag, e.prefix)
}

func errNoTag(ctx *context.Context) error {
	if p := monorepo.Prefix(ctx); p != "" {
		return ErrNoPrefixedTag{prefix: p}
	}
	return ErrNoTag
}

// placeholderTag is the tag used when there is none, e.g. in snapshots.
func placeholderTag(ctx *context.Context) string {
	return monorepo.Prefix(ctx) + "v0.0.0"
}

// matchArgs restricts a `git describe` to this subproject's tags.
func matchArgs(ctx *context.Context) []string {
	if p := monorepo.Pattern(ctx); p != "" {
		return []string{"--match", p}
	}
	return nil
}

// listArgs restricts a `git tag` listing to this subproject's tags.
func listArgs(ctx *context.Context) []string {
	if p := monorepo.Pattern(ctx); p != "" {
		return []string{"--list", p}
	}
	return nil
}

// getPrefixedFromEnv is getFromEnv, refusing a tag that lacks the configured
// monorepo.tag_prefix rather than silently releasing another subproject.
func getPrefixedFromEnv(ctx *context.Context, env string) func() ([]string, error) {
	fromEnv := getFromEnv(env)
	return func() ([]string, error) {
		tags, err := fromEnv()
		p := monorepo.Prefix(ctx)
		for _, tag := range tags {
			if p != "" && monorepo.Strip(ctx, tag) == tag {
				return nil, ErrTagWithoutPrefix{env: env, tag: tag, prefix: p}
			}
		}
		return tags, err
	}
}

func withPlaceholderTag(ctx *context.Context, info context.GitInfo) context.GitInfo {
	info.CurrentTag = placeholderTag(ctx)
	return info
}

// tagError keeps a misconfigured tag in the environment visible, and reports
// every other failure to find the current tag as there being no tag.
func tagError(ctx *context.Context, err error) error {
	var noPrefix ErrTagWithoutPrefix
	if errors.As(err, &noPrefix) {
		return err
	}
	return errNoTag(ctx)
}
