---
title: "Template Files"
description: "Render install scripts and other files from templates and publish them with the release."
weight: 70
---

`template_files` turns files in your repository into release assets by running
them through the template engine first. A typical use is an `install.sh` that
needs to know the version, tag or project name of the release it belongs to.

Each entry reads `src`, renders it with the same fields available everywhere
else in the configuration (`.ProjectName`, `.Version`, `.Tag`, `.Env`, and so
on), and writes the result to `dst` inside the `dist` directory. This happens
after the build and before archives are created.

```yaml {filename=".goreleaser.yaml"}
template_files:
  - # Identifier of the entry. Signing and other steps that filter by `ids`
    # can use it to pick these files.
    #
    # Default: 'default'.
    id: installer

    # The template to read, relative to the project root.
    # An entry whose src renders to an empty string is skipped.
    #
    # Templates: allowed.
    src: scripts/install.sh.tpl

    # Where to write the rendered file, relative to the `dist` directory.
    # It must stay inside `dist`. An entry whose dst renders to an empty
    # string is skipped.
    #
    # Templates: allowed.
    dst: "{{ .ProjectName }}_install.sh"

    # Permissions of the rendered file.
    #
    # Default: 0644.
    mode: 0755
```

## Where the files go

Every rendered file is registered as a `Templated File` artifact, so it is:

- uploaded to the GitHub, GitLab or Gitea release;
- uploaded by `blobs` like any other release asset;
- listed in the checksums file;
- signed by a `signs` entry with `artifacts: all` (narrow it with `ids`).

## Using the files in archives and images

The files are on disk under `dist` before archives and Docker images are
built, so you can reference them by path. For example, to ship the installer
inside each archive:

```yaml {filename=".goreleaser.yaml"}
archives:
  - files:
      - src: dist/{{ .ProjectName }}_install.sh
        dst: install.sh
```

and to copy it into a Docker build context:

```yaml {filename=".goreleaser.yaml"}
dockers_v2:
  - images: [example/mytool]
    extra_files:
      - dist/mytool_install.sh
```

Docker extra files keep their relative path inside the build context, so the
Dockerfile copies it with `COPY dist/mytool_install.sh /usr/local/bin/`. Both
examples assume the default `dist` directory; adjust the paths if you changed
`dist`.

{{< g_templates >}}
