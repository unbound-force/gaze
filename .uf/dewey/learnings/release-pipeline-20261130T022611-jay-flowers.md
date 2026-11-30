---
tag: release-pipeline
author: jay-flowers
category: gotcha
created_at: 2026-11-30T02:26:11Z
identity: release-pipeline-20261130T022611-jay-flowers
tier: draft
as_of: "gaze@6609377bbf724acc63000c757f9639db25ad991b"
---

When a caller workflow renames the *source* GitHub secret it forwards (e.g. `secrets.HOMEBREW_TAP_TOKEN` replacing `secrets.HOMEBREW_TAP_GITHUB_TOKEN`), the failure mode moves compared with shrinking the secret set. A missing/misnamed *signing* secret fails in ship's `settings` job before the tag is created (fail-fast, non-destructive), but a missing *tap* secret is consumed by the cask job that runs after preflight/tag/release/sign-macos, so the release publishes artifacts and only the cask push fails late. Recovery relies on the callee's preflight re-run detection, so the ordering prerequisite must be explicit: confirm the org secret exists under the exact new name before deleting the old repo secret, and prefer documenting that migration order in-repo rather than only in the PR description. Distinct from the caller/callee pin-contract risk (release-pipeline-20261130T012634): this is about *which* downstream job consumes the renamed secret and therefore *when* an empty value surfaces.
