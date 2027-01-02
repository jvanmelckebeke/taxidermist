---
type: Reference
title: taxidermist
description: The checker that keeps markdown frontmatter and YAML files to a declared schema.
tags: [schema, frontmatter, ci]
---

# taxidermist

taxidermist checks the frontmatter of markdown files, and plain YAML files, against a
schema a repo declares, and generates a how-to page per document type.

- Runs: nothing here is a service.
  - In repos' checks, through lab/ci's `taxidermist` action, which runs the release its
    `version` or `version-from` input names.
  - As a Go library in kits/orch-kit.
  - As the Python package, which runs the binary, in bus/contracts and bus/chronats.
  - On the desktop, as the `taxidermist` command.
- Repo: `$ORCH_MIRROR_PATH/claude-tools/taxidermist`, Gitea `claude-tools/taxidermist`.
  The README has the schema format, the commands and the JSON output.
- Reach: `taxidermist`, on PATH through `$ORCH_BIN_PATH`.
- Check: `taxidermist version`, then `taxidermist lint` and `taxidermist check` in a folder
  that has a `.taxidermist.yaml`, such as `example/` in the repo. Both exit 0 when it is
  clean. In CI the action's steps are `taxidermist / lint`, `taxidermist / check` and
  `taxidermist / docs --check`.
