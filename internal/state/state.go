// Package state saves what a release run learned to the dist directory, so a
// later process can pick the release up where the first one stopped.
//
// `goreleaser release --prepare` writes the state once everything up to
// publishing is done; `goreleaser publish`, `goreleaser announce` and
// `goreleaser continue` read it back instead of building again.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/caarlos0/log"
	"github.com/goreleaser/goreleaser/v2/internal/artifact"
	"github.com/goreleaser/goreleaser/v2/internal/yaml"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
	"github.com/goreleaser/goreleaser/v2/pkg/context"
)

// FileName is the name of the state file inside a dist directory.
const FileName = "context.json"

// formatVersion is bumped whenever a change to [File] means an older binary
// would misread a newer file, or the other way around.
const formatVersion = 1

// ErrNotFound is returned when a directory holds no state file.
var ErrNotFound = errors.New("no saved release state")

// File is the on-disk form of a release that has been prepared but not yet
// published.
//
// It holds everything a later process needs and cannot recompute without
// redoing the work: the effective configuration (with defaults applied), the
// git information, the version and date, the release notes, the skips the
// user asked for, and the artifact list.
//
// It never holds the environment or any token: those are read again from the
// environment of the process that resumes the release.
type File struct {
	Format int `json:"format"`

	// Dist is the dist directory as it was configured when the file was
	// written. It is informational: artifacts under it record their path
	// relative to it (see [Artifact.InDist]), and are found again under
	// whichever directory the file is read from, so a dist directory can be
	// copied to another machine or another path.
	Dist string `json:"dist"`

	// Config is the effective configuration, as YAML: the configuration
	// types only know how to round-trip through YAML.
	Config string `json:"config"`

	Git           context.GitInfo `json:"git"`
	Version       string          `json:"version"`
	Date          time.Time       `json:"date"`
	Semver        context.Semver  `json:"semver"`
	PreRelease    bool            `json:"prerelease,omitempty"`
	ModulePath    string          `json:"module_path,omitempty"`
	Snapshot      bool            `json:"snapshot,omitempty"`
	Partial       bool            `json:"partial,omitempty"`
	PartialTarget string          `json:"partial_target,omitempty"`
	ReleaseNotes  string          `json:"release_notes,omitempty"`
	ReleaseURL    string          `json:"release_url,omitempty"`
	Skips         []string        `json:"skips,omitempty"`
	Artifacts     []Artifact      `json:"artifacts"`

	// Split is set by `goreleaser release --split`: the split's name (its
	// goos or target), which is also the name of its dist subdirectory.
	Split string `json:"split,omitempty"`
	// SplitBy is how the release was split: "goos" or "target".
	SplitBy string `json:"split_by,omitempty"`
	// Targets lists, for a split, the build targets it built, by build id.
	Targets map[string][]string `json:"targets,omitempty"`
	// Merged is set on the state written by a `--merge` run.
	Merged bool `json:"merged,omitempty"`

	// dir is the name of the directory a split was read from, under the
	// merge's dist directory. Not saved.
	dir string
}

// Artifact is an artifact as saved in a [File].
type Artifact struct {
	artifact.Artifact

	// InDist is the artifact's path relative to the dist directory, for
	// artifacts that live inside it. Empty for everything else (image
	// references, files elsewhere in the repository), whose Path is used
	// as is.
	InDist string `json:"in_dist,omitempty"`
}

// Path returns the state file path inside the given dist directory.
func Path(dist string) string {
	return filepath.Join(dist, FileName)
}

// Capture builds a [File] from the given context.
func Capture(ctx *context.Context) (*File, error) {
	project := ctx.Config
	// includes were merged in when the configuration was loaded; keeping
	// them would make the resuming process fetch them all over again.
	project.Includes = nil
	cfg, err := yaml.Marshal(project)
	if err != nil {
		return nil, fmt.Errorf("could not serialize configuration: %w", err)
	}

	var skipped []string
	for k, v := range ctx.Skips {
		if v {
			skipped = append(skipped, k)
		}
	}
	slices.Sort(skipped)

	dist, err := filepath.Abs(ctx.Config.Dist)
	if err != nil {
		return nil, fmt.Errorf("could not resolve dist directory: %w", err)
	}
	list := ctx.Artifacts.List()
	arts := make([]Artifact, 0, len(list))
	for _, a := range list {
		b := Artifact{Artifact: *a}
		b.TypeS = b.Type.String()
		b.InDist = inDist(b.Artifact, dist)
		b.Path = filepath.ToSlash(b.Path)
		arts = append(arts, b)
	}

	return &File{
		Format:        formatVersion,
		Dist:          filepath.ToSlash(ctx.Config.Dist),
		Config:        string(cfg),
		Git:           ctx.Git,
		Version:       ctx.Version,
		Date:          ctx.Date,
		Semver:        ctx.Semver,
		PreRelease:    ctx.PreRelease,
		ModulePath:    ctx.ModulePath,
		Snapshot:      ctx.Snapshot,
		Partial:       ctx.Partial,
		PartialTarget: ctx.PartialTarget,
		ReleaseNotes:  ctx.ReleaseNotes,
		ReleaseURL:    ctx.ReleaseURL,
		Skips:         skipped,
		Artifacts:     arts,
	}, nil
}

// Write saves the state of the given context to its dist directory.
func Write(ctx *context.Context) error {
	f, err := Capture(ctx)
	if err != nil {
		return err
	}
	return f.WriteTo(ctx.Config.Dist)
}

// WriteTo saves the file into the given directory.
func (f *File) WriteTo(dir string) error {
	bts, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("could not serialize release state: %w", err)
	}
	path := Path(dir)
	log.WithField("path", path).Debug("writing release state")
	if err := os.WriteFile(path, bts, 0o644); err != nil { //nolint:gosec
		return fmt.Errorf("could not write release state: %w", err)
	}
	return nil
}

// Read reads the state file in the given dist directory.
func Read(dir string) (*File, error) {
	path := Path(dir)
	bts, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s does not exist", ErrNotFound, path)
	}
	if err != nil {
		return nil, fmt.Errorf("could not read release state: %w", err)
	}
	var f File
	if err := json.Unmarshal(bts, &f); err != nil {
		return nil, fmt.Errorf("could not parse release state %s: %w", path, err)
	}
	if f.Format != formatVersion {
		return nil, fmt.Errorf(
			"release state %s has format %d, this version of goreleaser reads format %d: prepare the release again with this version",
			path, f.Format, formatVersion,
		)
	}
	return &f, nil
}

// Project parses the effective configuration saved in the file.
func (f *File) Project() (config.Project, error) {
	cfg, err := config.LoadReader(strings.NewReader(f.Config))
	if errors.Is(err, config.ErrProConfig) {
		// The file was written by this binary from a configuration it had
		// already accepted, so the only extra keys can be ones it ignores.
		err = nil
	}
	if err != nil {
		return cfg, fmt.Errorf("could not load the saved configuration: %w", err)
	}
	return cfg, nil
}

// Restore copies the saved state into ctx, whose configuration should come
// from [File.Project].
//
// dir is the directory the file was read from: it becomes the dist
// directory, and artifacts saved under the old dist directory are moved
// under it.
func (f *File) Restore(ctx *context.Context, dir string) {
	ctx.Config.Dist = dir
	ctx.Git = f.Git
	ctx.Version = f.Version
	ctx.Date = f.Date
	ctx.Semver = f.Semver
	ctx.PreRelease = f.PreRelease
	ctx.ModulePath = f.ModulePath
	ctx.Snapshot = f.Snapshot
	ctx.Partial = f.Partial
	ctx.PartialTarget = f.PartialTarget
	ctx.ReleaseNotes = f.ReleaseNotes
	ctx.ReleaseURL = f.ReleaseURL
	for _, s := range f.Skips {
		ctx.Skips[s] = true
	}
	for _, a := range f.Artifacts {
		ctx.Artifacts.Add(a.at(dir))
	}
}

// at returns the artifact with its path moved under dir, if it was saved
// from inside the dist directory.
func (a Artifact) at(dir string) *artifact.Artifact {
	out := a.Artifact
	if a.InDist != "" {
		out.Path = filepath.Join(dir, filepath.FromSlash(a.InDist))
	} else {
		out.Path = filepath.FromSlash(out.Path)
	}
	return &out
}

// inDist returns the artifact path relative to the absolute dist path, or
// an empty string if it is not a file inside it.
func inDist(a artifact.Artifact, dist string) string {
	if !isFile(a) {
		return ""
	}
	path, err := filepath.Abs(a.Path)
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(dist, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.ToSlash(rel)
}

// isFile reports whether the artifact's path is a file on disk, rather than
// e.g. an image reference.
func isFile(a artifact.Artifact) bool {
	switch a.Type {
	case artifact.DockerImage,
		artifact.DockerManifest,
		artifact.PublishableDockerImage,
		artifact.DockerImageV2,
		artifact.Snapcraft:
		return false
	default:
		return a.Path != ""
	}
}
