package config

import "github.com/goreleaser/goreleaser/v2/pkg/config/includes"

// Include is one entry of the top-level includes list. The types live in
// the includes package, which expands them before the configuration is
// decoded.
type Include = includes.Include
