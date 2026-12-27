package config

// Monorepo configures releasing one subproject of a repository that holds
// several, each versioned by its own family of prefixed tags.
type Monorepo struct {
	// TagPrefix is the prefix every tag of this subproject carries, e.g.
	// "cluster/" for tags like "cluster/v1.2.0". Only tags with the prefix
	// are considered, and the prefix is dropped from the version.
	TagPrefix string `yaml:"tag_prefix,omitempty" json:"tag_prefix,omitempty"`

	// Dir is the subproject's directory, relative to the repository root.
	// Builds default to it, and the changelog only lists commits touching it.
	Dir string `yaml:"dir,omitempty" json:"dir,omitempty"`
}
