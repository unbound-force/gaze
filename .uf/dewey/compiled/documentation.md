---
topic: documentation
tier: draft
compiled_at: 2026-12-14T07:34:03Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - documentation-20261029T121752-jay-flowers
  - documentation-20261030T201226-jay-flowers
  - documentation-20261101T193415-jay-flowers
---

# documentation

## Plan the documentation sweep from search results

At spec time, search the full user-facing documentation tree rather than treating a hand-written file list or the Documentation Validation Gate’s standard checklist as exhaustive. [documentation-20261029T121752-jay-flowers, documentation-20261030T201226-jay-flowers, documentation-20261101T193415-jay-flowers]

- For a file rename or scaffold-set change, grep for the old filename across the entire user-facing docs tree, not just in file tables and ownership lists. [documentation-20261029T121752-jay-flowers]
- For a shared-helper change, grep `docs/` for the helper name and update every page that describes its contract, including pages outside the gate’s standard list of `README.md`, `AGENTS.md`, GoDoc, and spec artifacts. [documentation-20261030T201226-jay-flowers]
- For a behavior change, also grep for phrases that describe the old contract, such as format-family enumerations, adapter invocation strings, and agent data-flow wording like `gaze-reporter`; searches limited to removed symbols can miss prose that is now stale. [documentation-20261101T193415-jay-flowers]
- Record an explicit N/A decision for every `docs/` file deliberately excluded from the sweep. [documentation-20261101T193415-jay-flowers]

## Check transcripts, command references, and architecture guides

When scaffold output changes, review embedded console transcripts as well as the affected command’s CLI reference: `docs/guides/opencode-integration.md` shows a `gaze init` transcript naming every scaffolded file, and `docs/reference/cli/init.md`, linked from the README command table, documents the scaffolded-files tree, ownership model, and example output. [documentation-20261029T121752-jay-flowers]

When a helper contract changes, check extension-author guides even if the validation gate does not list them: the `redact-env-values-from-adapter-stderr` change updated `docs/guides/ci-integration.md`, `docs/guides/ai-reports.md`, and `AGENTS.md` but left the `runSubprocess` and `formatStderrSuffix` descriptions in `docs/architecture/extending.md` without the detail that environment values are redacted before truncation. [documentation-20261030T201226-jay-flowers]

For Spec 040, relying on an enumerated file list and a removed-symbol sweep would have missed contract descriptions at `docs/architecture/extending.md:189`, `docs/architecture/overview.md:20` and `:100`, `docs/reference/cli/report.md:51`, and `docs/reference/cli/docscan.md:3`. [documentation-20261101T193415-jay-flowers]
