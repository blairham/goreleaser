package state

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/caarlos0/log"
	"github.com/goreleaser/goreleaser/v2/internal/artifact"
	"github.com/goreleaser/goreleaser/v2/pkg/config"
)

// ErrNoSplits is returned when a dist directory holds no split.
var ErrNoSplits = errors.New("no split release state found")

// Splits reads the state of every split in the subdirectories of dist, as
// written by `goreleaser release --split`, sorted by split name.
func Splits(dist string) ([]*File, error) {
	entries, err := os.ReadDir(dist)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("could not read %s: %w", dist, err)
	}
	var splits []*File
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(dist, e.Name())
		if _, err := os.Stat(Path(dir)); err != nil {
			continue
		}
		f, err := Read(dir)
		if err != nil {
			return nil, err
		}
		if f.Split == "" {
			return nil, fmt.Errorf("%s was not written by `goreleaser release --split`", Path(dir))
		}
		// CI artifact downloads may name the directory after the artifact
		// rather than the split, so remember where it actually is.
		f.dir = e.Name()
		splits = append(splits, f)
	}
	if len(splits) == 0 {
		return nil, fmt.Errorf(
			"%w: %s has no subdirectory holding a %s: put the dist directory of every split there first",
			ErrNoSplits, dist, FileName,
		)
	}
	return splits, nil
}

// Merge combines the states of the given splits into the state of one
// release whose dist directory is the parent of theirs.
//
// The splits must come from the same commit, tag and version, and split
// the release the same way. Between them they must have built every target
// of every build in the configuration: a missing target is a missing split.
func Merge(splits []*File) (*File, error) {
	if len(splits) == 0 {
		return nil, ErrNoSplits
	}
	first := splits[0]
	for _, s := range splits[1:] {
		if err := sameRelease(first, s); err != nil {
			return nil, err
		}
	}

	merged := *first
	merged.Split = ""
	merged.Targets = nil
	merged.Partial = false
	merged.PartialTarget = ""
	merged.Merged = true
	merged.Dist = filepath.ToSlash(filepath.Dir(filepath.FromSlash(first.Dist)))
	merged.Artifacts = nil

	seen := map[string]string{}
	built := map[string][]string{}
	builtBy := map[string]string{}
	for _, s := range splits {
		for id, targets := range s.Targets {
			for _, t := range targets {
				key := id + ":" + t
				if other, ok := builtBy[key]; ok {
					return nil, fmt.Errorf("splits %q and %q both built %s: each target must be built by one split only", other, s.Split, key)
				}
				builtBy[key] = s.Split
			}
			built[id] = append(built[id], targets...)
		}
		for _, a := range s.Artifacts {
			if a.Type == artifact.Metadata {
				// each split's metadata.json; the merge writes its own.
				continue
			}
			if a.InDist != "" {
				a.InDist = cmp.Or(s.dir, s.Split) + "/" + a.InDist
			}
			// meta archives, extra files and the like come out of every
			// split the same: keep the first.
			key := fmt.Sprintf("%d|%s|%s|%s|%s", a.Type, a.Name, a.Goos, a.Goarch, a.Target)
			if other, ok := seen[key]; ok && other != s.Split {
				log.WithField("name", a.Name).
					WithField("split", s.Split).
					WithField("kept", other).
					Debug("artifact already merged from another split")
				continue
			}
			if _, ok := seen[key]; !ok {
				seen[key] = s.Split
			}
			merged.Artifacts = append(merged.Artifacts, a)
		}
	}

	cfg, err := merged.Project()
	if err != nil {
		return nil, err
	}
	if err := allTargetsBuilt(cfg, built, splitNames(splits)); err != nil {
		return nil, err
	}
	return &merged, nil
}

func sameRelease(a, b *File) error {
	for _, check := range []struct {
		what   string
		va, vb any
	}{
		{"commit", a.Git.FullCommit, b.Git.FullCommit},
		{"tag", a.Git.CurrentTag, b.Git.CurrentTag},
		{"version", a.Version, b.Version},
		{"snapshot", a.Snapshot, b.Snapshot},
		{"split mode", a.SplitBy, b.SplitBy},
	} {
		if check.va != check.vb {
			return fmt.Errorf(
				"splits %q and %q are not the same release: %s %v != %v",
				a.Split, b.Split, check.what, check.va, check.vb,
			)
		}
	}
	return nil
}

func allTargetsBuilt(cfg config.Project, built map[string][]string, splits []string) error {
	var missing []string
	for _, b := range cfg.Builds {
		if b.Skip == "true" {
			continue
		}
		for _, t := range b.Targets {
			if !slices.Contains(built[b.ID], t) {
				missing = append(missing, b.ID+":"+t)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf(
		"missing split: no split built %s (splits found: %s)",
		strings.Join(missing, ", "),
		strings.Join(splits, ", "),
	)
}

func splitNames(splits []*File) []string {
	names := make([]string, 0, len(splits))
	for _, s := range splits {
		names = append(names, s.Split)
	}
	return names
}
