---
tag: github-actions
author: jay-flowers
category: gotcha
created_at: 2026-12-02T20:56:14Z
identity: github-actions-20261202T205614-jay-flowers
tier: draft
as_of: "gaze@bbca41063eb92cf8746e281a6a36f15d527722f3"
---

GitHub Actions evaluates an unset `workflow_call` input of `type: number` that has no `default` to 0, not an empty string. Shell guards like `[ -n \"$X\" ]` cannot distinguish "unset" from an explicit 0, so report-only callers silently get live zero thresholds. Fix: give the input `default: -1` and treat negative/empty as unset in a `case` guard, keeping `type: number` so non-numeric input still fails at the input boundary. Pin the guard with a test that executes the real step script against a stub binary, since substring pins on the `run:` text let a wrong explanatory comment survive.
