---
tag: github-actions
author: jay-flowers
category: gotcha
created_at: 2026-12-02T20:56:15Z
identity: github-actions-20261202T205615-jay-flowers
tier: draft
as_of: "gaze@bbca41063eb92cf8746e281a6a36f15d527722f3"
---

GitHub Actions evaluates an unset `type: number` workflow_call input with no `default` to 0 — never to an empty string — so shell guards like `[ -n \"$X\" ]` cannot distinguish "caller omitted the input" from "caller explicitly passed 0". When 0 is a meaningful live value (e.g. a zero-tolerance CI threshold), declare `default: -1` as an unset sentinel and guard with a `case` that skips `-*` and empty values, keeping 0 live. Pin both layers in tests: the YAML `default: -1` on the input, and the executed guard behavior. Observed in unbound-force/gaze #458: every caller omitting the reusable AI-report workflow's threshold inputs ran with all three thresholds at 0 and failed on any nonempty CRAPload, despite docs promising report-only.
