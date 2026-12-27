package config

// Partial configures how `goreleaser release --split` divides a release
// between machines.
type Partial struct {
	// By is what each split builds: every target of one GOOS ("goos"), or a
	// single target ("target").
	By string `yaml:"by,omitempty" json:"by,omitempty" jsonschema:"enum=goos,enum=target,default=goos"`
}
