---
tag: ci-pipeline
author: jay-flowers
category: pattern
created_at: 2026-12-28T22:29:09Z
identity: ci-pipeline-20261228T222909-jay-flowers
tier: draft
as_of: "unbound-force/gaze@41c5bbcff76ca7384d37285aaf061433eebb8521"
evidence:
  - "unbound-force/gaze#597"
  - ".github/workflows/test.yml"
  - "cmd/gaze/ci_workflow_test.go"
---

A CI job that builds the comparison base for a required PR gate deadlocks the repository when it hard-fails on a red base commit: every code PR — including the one that fixes main — is blocked by a failure it did not cause. The available design is asymmetric tolerance: the PR's own test job stays strict (its failures are the PR's to fix), while the base job continues past a failing test run when it still wrote coverage (step-level continue-on-error plus a check step), failing closed only when the profile is missing, empty, or mode-line-only ([ ! -s coverage.out ] || ! grep -qv '^mode:' coverage.out — grep's exit 2 on an unreadable file also fails closed). Disclose the residual risk — a low base lets small regressions through the gate — in the ::warning:: text and the repo's CI documentation, gate the check on steps.<id>.outcome (not .conclusion, which continue-on-error forces to success), and pin the wiring with a test that parses the workflow and executes the real check script against written/no/empty/mode-only profiles.
