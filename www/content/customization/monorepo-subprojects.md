---
title: "Monorepo subprojects"
linkTitle: Monorepo subprojects
description: "Release one subproject of a repository from its own prefixed tags."
weight: 26
---

A repository can hold several independently versioned projects. Give each
one its own family of tags, all starting with the same prefix, and its own
GoReleaser configuration, and each can be released on its own schedule:

```text
cluster/v1.2.0   -> releases ./cluster as version 1.2.0
agent/v0.4.1     -> releases ./agent   as version 0.4.1
```

## Configuration

```yaml {filename="cluster/.goreleaser.yaml"}
project_name: cluster

monorepo:
  # Only tags starting with this are considered. Required.
  tag_prefix: cluster/

  # Directory of the subproject, relative to the repository root. Optional.
  dir: cluster
```

Run GoReleaser from the repository root and point it at the subproject's
configuration:

```sh
goreleaser release --clean -f cluster/.goreleaser.yaml
```

## Tags and versions

With a `tag_prefix`, every other tag in the repository is invisible:

- the **current tag** is the newest prefixed tag on `HEAD`, falling back to
  the nearest prefixed tag behind it (which then fails the usual "tag was not
  made against this commit" check outside of a snapshot);
- the **previous tag** is the nearest prefixed tag behind the current one,
  however many tags of other subprojects sit between the two;
- `GORELEASER_CURRENT_TAG` and `GORELEASER_PREVIOUS_TAG` must carry the
  prefix, and are refused if they do not;
- if no prefixed tag exists at all, a release fails and names the prefix;
  a snapshot carries on with `<prefix>v0.0.0`.

The prefix is dropped wherever a version is wanted, and kept wherever the git
tag itself is wanted:

| Field                  | `cluster/v1.2.0` gives      |
| ---------------------- | --------------------------- |
| `.Version`             | `1.2.0`                     |
| `.Tag`                 | `v1.2.0`                    |
| `.PreviousTag`         | `v1.1.0`                    |
| `.Summary`             | `v1.2.0-3-gabc1234`         |
| `.PrefixedTag`         | `cluster/v1.2.0`            |
| `.PrefixedPreviousTag` | `cluster/v1.1.0`            |
| `.PrefixedSummary`     | `cluster/v1.2.0-3-gabc1234` |
| `.Major` and friends   | parsed from `v1.2.0`        |

Without a `monorepo` section the `Prefixed` fields equal their plain
counterparts, so templates can use them unconditionally.

The release created on GitHub, GitLab or Gitea is attached to the full tag,
and artifact download URLs point at it. Its default name is
`{{ .ProjectName }} {{ .Tag }}`, e.g. `cluster v1.2.0`, so subprojects that
happen to share a version still get distinguishable releases.

A prefix need not end in `/`. `tag_prefix: v` makes a single project ignore
every tag that does not start with `v`.

## What `dir` changes

- Every build without its own `dir` runs in the subproject's directory.
- The changelog only lists commits that touched the subproject's directory,
  by defaulting [`changelog.paths`](#changelog-paths) to it.

Other relative paths (archive `files`, release `extra_files`, Docker contexts
and so on) are still resolved from the directory GoReleaser runs in, the
repository root. Spell them out with the subproject's directory in front.

## Changelog paths

`changelog.paths` works with or without `monorepo`: it limits a `use: git`
changelog to the commits that touched at least one of the given paths. They
are git pathspecs, relative to the directory GoReleaser runs in.

```yaml
changelog:
  paths:
    - cluster/
    - go.mod
```

Setting it replaces the `monorepo.dir` default rather than adding to it. The
other changelog sources ask the SCM to compare two tags, which cannot be
limited to a path, so they ignore it with a warning.

## Not covered

- Go module proxying (`gomod.proxy`) has not been adapted: it passes the full
  tag to `go get`, and is untested with a prefix.
