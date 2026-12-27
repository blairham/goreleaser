---
title: "Prepare, then publish"
description: "Build and package a release in one step, then publish and announce it in a later one, without building again."
weight: 112
---

A release does not have to happen in a single `goreleaser release` run. You
can stop it right before anything leaves your machine, look at what was
produced, and finish it later, from the same job or from a different one.

## Commands

```sh
# build, package, checksum and sign, but publish nothing
goreleaser release --clean --prepare

# upload the artifacts, push images, update package managers
goreleaser publish

# send the announcements
goreleaser announce

# or do publish and announce in one go
goreleaser continue
```

`goreleaser release --prepare` runs every step a normal release runs up to
publishing. When it is done it writes the release state to
`dist/context.json`, next to `artifacts.json` and `metadata.json`.

`publish`, `announce` and `continue` read that file instead of starting over.
Nothing is built again and no hooks run again. They take these flags:

| Flag | Meaning |
| --- | --- |
| `--dist` | Directory holding the prepared release. Defaults to the configuration's `dist`, or `./dist`. |
| `-f`, `--config` | Configuration file, only read to find `dist` when `--dist` is not given. |
| `--skip` | Skip steps of this run, with the same values as `goreleaser release --skip`. |
| `--fail-fast` | Stop publishing at the first error. |
| `-p`, `--parallelism` | How many tasks to run at once. |
| `--timeout` | Timeout for the whole run. |
| `--merge` | Combine the splits of a [split release](../split/) instead of reading one prepared release. |

## What is saved

`dist/context.json` holds what the later run cannot work out on its own
without redoing the build:

- the effective configuration, with every default filled in;
- the git state (tag, previous tag, commit, and so on), version and date;
- the release notes;
- the `--skip` values the release was prepared with;
- the artifact list. Artifacts inside the dist directory are recorded relative
  to it, so the directory can be copied to another machine or path.

It never holds environment variables or tokens. `publish`, `announce` and
`continue` read those from their own environment, so the job that publishes
needs the SCM token and any other secret your publishers use, while the job
that prepares might not.

`goreleaser publish` writes the file back when it finishes, so a later
`goreleaser announce` knows the release URL.

## Moving a prepared release between jobs

Upload the whole dist directory from the job that prepared the release, and
download it to the same place in the job that publishes. The publishing job
also needs a checkout of the repository at the same commit, since some
publishers read files from it.

```yaml {filename=".github/workflows/release.yml"}
jobs:
  prepare:
    runs-on: ubuntu-latest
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
          args: release --clean --prepare
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
      - uses: actions/upload-artifact@v4
        with:
          name: dist
          path: dist

  publish:
    needs: prepare
    runs-on: ubuntu-latest
    environment: release
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - uses: actions/download-artifact@v4
        with:
          name: dist
          path: dist
      - uses: goreleaser/goreleaser-action@v6
        with:
          distribution: goreleaser
          version: "~> v2"
          args: continue
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
```

Replace the action's `distribution` and `version` with however you install
this build of GoReleaser.

## Notes

- A snapshot prepared with `--snapshot` is never published: `publish` sees
  that publishing was skipped when it was prepared, and skips it again.
- Docker images built by `dockers` are built by the preparing run and pushed
  by `publish`, so both must run on the same machine for those. Images from
  `dockers_v2` and `kos` are built and pushed during `publish`.
- The state file is tied to the version of GoReleaser that wrote it. Prepare
  and publish with the same version.
