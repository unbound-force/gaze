---
tag: release-pipeline
author: jay-flowers
category: gotcha
created_at: 2026-12-15T17:45:04Z
identity: release-pipeline-20261215T174504-jay-flowers
tier: draft
as_of: "gaze@f604f068de8443174e2731c1238e75b6803cae19"
---

The gaze release-prep bump PRs (moving the reusable workflow's `gaze-version` default to the release tag) are enforced by `.github/scripts/validate-ai-report-default.sh`, which parses ONLY the workflow file's default — docs consistency is entirely unenforced and a stale docs default passes CI silently. The complete touchpoint set, verified across the v2.4.0-through-v2.9.0 bumps: the workflow `default:` value, ci-integration.md prose (default claim), the inputs-table `gaze-version` row, both consumer examples (`uses:` pin and `gaze-version:` value), docs/reference/cli/init.md `--gaze-version` example, and the AGENTS.md Recent Changes entry. When reviewing or authoring one of these bumps, grep the OLD tag across docs/ and .github/workflows/ to confirm every current-state reference moved; remaining hits should be only historical records (AGENTS.md entries, specs/, openspec/changes/) and synthetic test fixtures.
