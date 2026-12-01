---
tag: gaze-init-ci-node-scaffolded-workflow-up
author: jay-flowers
category: gotcha
created_at: 2026-12-01T06:42:20Z
identity: gaze-init-ci-node-scaffolded-workflow-up-20261201T064220-jay-flowers
tier: draft
as_of: "gaze@7587e27efbac191507eb79bdcc1909d8e3c6ca4e"
---

A hidden-component assertion is sensitive to environment-provided temp directories: if the check inspects the absolute upload path, a dot in $RUNNER_TEMP (common on macOS) false-positives. Scoping the check to the template-controlled suffix below the runner-temp root — by stripping the prefix first — keeps the guard precise to the scaffold's own decision while tolerating host-specific temp locations.
