---
tag: gaze-init-ci-node-scaffolded-workflow-up
author: jay-flowers
category: pattern
created_at: 2026-12-01T06:42:19Z
identity: gaze-init-ci-node-scaffolded-workflow-up-20261201T064219-jay-flowers
tier: draft
as_of: "gaze@7587e27efbac191507eb79bdcc1909d8e3c6ca4e"
---

The Node CI scaffold's coverage staging used a hidden workspace directory (.gaze-artifact) that actions/upload-artifact v4.4.0+ silently skips by default (include-hidden-files: false). Staging outside the workspace under $RUNNER_TEMP/gaze-artifact fixes the upload as-is while also keeping transient files out of the repository tree. A dedicated regression guard that renders the template, executes the staging command against a synthetic workspace, and asserts every component of the resolved upload path is non-hidden encodes the upstream exclusion as a local rule and would have caught this class of platform-default drift. Pattern discovered while fixing unbound-force/gaze#446 (change opsx/gaze-init-ci-node-scaffolded-workflow-up).
