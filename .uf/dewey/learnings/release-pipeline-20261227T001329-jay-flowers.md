---
tag: release-pipeline
author: jay-flowers
category: pattern
created_at: 2026-12-27T00:13:29Z
identity: release-pipeline-20261227T001329-jay-flowers
tier: draft
as_of: "gaze@8afafe17c5257ffe1e8a488d12881b4cd67ed4f9"
---

A grouped reusable-workflow pin bump gets uneven validation from PR CI, by trigger type: pull_request/push-triggered call sites (scope-classification jobs) execute the new pin on the bump PR's own runs, and a Dependabot-automerge call site runs from the PR head on the very bump PR that pins it — but workflow_dispatch-only pipelines (release) first execute the new pin only at the next manual dispatch, and the caller's guard tests (format regexes, with:/secrets assertions) cannot see the callee's acceptance. Assess the dispatch-triggered pin by confirming callee parity between the old and new pins (byte-identical consumed workflows mean no behavioral risk), then treat the next dispatch as the validation point; dispatch failures are recoverable when the callee's preflight gates run before anything is tagged or published.
