---
title: "Split builds, merge the release"
description: "Build each operating system or target on its own machine, then combine the results into one release."
weight: 113
---

Some builds want a native machine: CGO, code signing and notarization on
macOS, Windows-only packaging, or a build that is too slow to cross-compile
everything in one job. You can run the build part of a release once per
operating system (or once per target), each on its own runner, and then
combine the results in one last job that checksums, signs, publishes and
announces.

This builds on [preparing a release and publishing it later](../prepare/).

## Configuration

```yaml {filename=".goreleaser.yaml"}
partial:
  # What each split builds:
  # - goos: every target of one operating system;
  # - target: exactly one target.
  #
  # Default: goos.
  by: goos
```

You do not need the `partial` section at all if splitting by operating system
suits you.

## Commands

On each build machine:

```sh
goreleaser release --clean --split
```

Then, on the machine that finishes the release, with every split's output
gathered under `dist/`:

```sh
# merge, publish and announce
goreleaser continue --merge

# or in two steps
goreleaser publish --merge
goreleaser announce --merge
```

`--merge` takes the same flags as `publish`, `announce` and `continue` do
without it.

## Choosing what a split builds

A split works out what to build from its environment:

| Variable | Effect |
| --- | --- |
| `TARGET` | Build exactly this target, e.g. `linux_arm64_v8.0` or, for a Rust build, `aarch64-apple-darwin`. It takes precedence over everything below, even with `by: goos`. For Go builds, the default suffix is added when missing, so `linux_amd64` means `linux_amd64_v1`. |
| `GGOOS` | The operating system to build. Only selects targets; nothing else sees it. |
| `GOOS` | Used when `GGOOS` is not set. Unlike `GGOOS`, it is in the environment of everything the run starts, hooks included. |
| `GGOARCH`, `GOARCH` | The architecture, the same way. Only used with `by: target`. |

With none of them set, the split builds for the machine it runs on.

Each split writes its output to its own subdirectory of `dist`, named after
what it built: `dist/linux`, `dist/darwin`, `dist/windows` with `by: goos`,
or `dist/linux_amd64_v1` and so on with `by: target`. Next to the binaries and
archives sits `context.json`, which records the split and the targets it
built.

A split that matches no target fails, rather than producing an empty
directory that would only fail later.

## What runs where

Each split runs:

- the `before` hooks;
- the builds of its targets, UPX, binary signing and macOS notarization;
- archives, Linux packages, makeself, snaps, flatpaks and Homebrew bottles.

A split does not need an SCM token, since it never publishes.

The merge runs, once, on everything the splits produced:

- the changelog and the source archive;
- source RPMs, SBOMs, checksums and signing;
- package manager manifests (Homebrew, Scoop, Winget, Nix, AUR, Krew,
  Chocolatey);
- Docker images (`dockers`, `dockers_v2`) and `kos`;
- then publishing and announcing.

The merge does not build anything, and does not run the `before` hooks
again. It needs a checkout of the repository at the same commit, with its
history (`fetch-depth: 0` on GitHub Actions), for the changelog and the source
archive. It also needs whatever the Docker images need, such as `docker
buildx` for multi-platform images.

## Gathering the splits

`--merge` reads every subdirectory of `dist` that holds a `context.json`. The
subdirectory's name does not matter, so the layout your CI system gives you
when it downloads each split's output into `dist/` works as is.

Before doing anything, the merge checks that:

- the splits all come from the same commit and tag, and have the same version;
- every target of every build was built by exactly one split. If a split is
  missing, it says which targets nobody built.

## GitHub Actions

This splits by operating system across three native runners, then merges
on Linux.

```yaml {filename=".github/workflows/release.yml"}
name: release

on:
  push:
    tags: ["v*"]

permissions:
  contents: write

jobs:
  split:
    strategy:
      matrix:
        include:
          - os: ubuntu-latest
            goos: linux
          - os: macos-latest
            goos: darwin
          - os: windows-latest
            goos: windows
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - uses: actions/setup-go@v5
        with:
          go-version: stable
      - uses: goreleaser/goreleaser-action@v6
        with:
          distribution: goreleaser
          version: "~> v2"
          args: release --clean --split
        env:
          GGOOS: ${{ matrix.goos }}
      - uses: actions/upload-artifact@v4
        with:
          name: dist-${{ matrix.goos }}
          path: dist/${{ matrix.goos }}

  merge:
    needs: split
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - uses: actions/download-artifact@v4
        with:
          # each split lands in dist/dist-<goos>
          pattern: dist-*
          path: dist
      - uses: goreleaser/goreleaser-action@v6
        with:
          distribution: goreleaser
          version: "~> v2"
          args: continue --merge
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
```

Replace the action's `distribution` and `version` with however you install
this build of GoReleaser. If you cache `dist` or Go build output between runs,
key the cache on the tag, so a snapshot's splits never mix with a release's.

## Limitations

- With `by: target`, a universal binary for macOS cannot be built, since its
  two halves come from different splits. Split by `goos` if you use
  `universal_binaries`.
- A build skipped with a template in `skip` still counts as expected by the
  merge, unless the template is literally `true`.
- Targets that are not tied to an operating system (the `all` target of the
  Python builders) are never chosen by `by: goos`. Give that split an explicit
  `TARGET`.
- Run every split and the merge with the same version of GoReleaser.
