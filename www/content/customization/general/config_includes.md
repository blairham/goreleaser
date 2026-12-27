---
title: "Including Configuration Files"
linkTitle: Including Configuration Files
description: "Layer shared configuration fragments from local files or URLs under your .goreleaser.yaml."
weight: 51
---

{{< g_version "v2.21-unreleased" >}}

When several projects share most of their release setup, keep the common
parts in one fragment and pull it into each project with the top-level
`includes` key. A fragment is an ordinary piece of GoReleaser configuration;
it can hold any top-level key, `includes` among them.

```yaml {filename=".goreleaser.yaml"}
version: 2

includes:
  # A file on disk. Relative paths are resolved against the directory
  # GoReleaser runs in, not against the file that names them.
  - from_file:
      path: ./release/common.yaml

  # A file over HTTP(S).
  - from_url:
      url: https://config.example.com/goreleaser/signing.yaml
      # Optional request headers. Values may name environment variables
      # as $NAME or ${NAME}; they are expanded before the request is sent.
      headers:
        Authorization: "Bearer ${CONFIG_TOKEN}"

  # A URL without a scheme is fetched from raw.githubusercontent.com,
  # so this reads https://raw.githubusercontent.com/my-org/release-config/main/nfpm.yaml
  - from_url:
      url: my-org/release-config/main/nfpm.yaml

project_name: myapp
```

Each entry sets exactly one of `from_file` or `from_url`.

## How fragments are combined

- Includes are applied in the order they are listed, so when two of them set
  the same value, the later one wins.
- The file that lists the includes always wins over all of them. Anything you
  write in `.goreleaser.yaml` itself overrides what a fragment says.
- Mappings are combined key by key. If a fragment sets `release.draft` and
  your file sets `release.github.name`, the result has both.
- Everything else — strings, numbers, booleans and **lists** — is replaced
  whole. A list in your file does not add to a fragment's list of the same
  name; it takes its place. For example, if a fragment declares `archives`
  and your file declares `archives` too, only your file's archives are used.
- A fragment may itself have `includes`. They are expanded first, with the
  same rules, before the fragment is merged into the file that named it.
- Including the same fragment from two places is fine. A fragment that
  (directly or through others) includes itself is an error.
- YAML anchors and aliases work inside a fragment, but an alias cannot point
  at an anchor defined in a different file.

The merged result is checked exactly like a single file, so an unknown key in
a fragment is reported just as it would be in `.goreleaser.yaml`. Run
`goreleaser check` to see the outcome of your includes.
