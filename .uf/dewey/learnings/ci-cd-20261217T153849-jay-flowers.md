---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-12-17T15:38:49Z
identity: ci-cd-20261217T153849-jay-flowers
tier: draft
as_of: "gaze@ae236f07b26256d5a12d6b74d941495c9d45db03"
---

An advisory CI check — a workflow outside the sole required aggregate (CI OK) and outside branch protection — detects without enforcing precisely on automated merge lanes: chore PRs approved and auto-merged by automation satisfy only the required check, so a failing advisory check has no human consumer and the guarded condition silently re-enters the repo. Observed designing gaze's name-guard (PR #543): learnings are auto-generated from fleet session content that can carry the forbidden name, then auto-merged on CI OK alone. When a guard exists to stop reintroduction, wire it into the required path through the org's safe-settings ruleset — a workflow that reports on every PR (no scope gating) is safe to require, unlike skipped matrix legs, which hang chore PRs — or document an explicit failure-review owner for the automated lanes.
