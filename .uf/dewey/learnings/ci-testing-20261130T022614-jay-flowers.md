---
tag: ci-testing
author: jay-flowers
category: gotcha
created_at: 2026-11-30T02:26:14Z
identity: ci-testing-20261130T022614-jay-flowers
tier: draft
as_of: "gaze@6609377bbf724acc63000c757f9639db25ad991b"
---

When weighting the severity of a missing negative-space guard for a deleted CI secret reference, first establish whether the guarded-against reintroduction is behaviorally live. In gaze PR #436's re-review, .goreleaser.yaml's removed `token: \"{{ .Env.HOMEBREW_TAP_GITHUB_TOKEN }}\"` had zero test coverage, but the reference was provably inert: the caller passes HOMEBREW_TAP_TOKEN to ship, ship exports only that name for its publish-cask job, so the mismatched .Env.HOMEBREW_TAP_GITHUB_TOKEN template always expanded empty — gaze v2.6.0 shipped an install-canary-verified cask with the line present and the name unresolvable, and the PR deletes the repository secret so the name can never resolve again. A retired name the callee cannot export makes re-introduction dead code rather than a misdirected credential, downgrading the coverage gap from failure-prevention (MEDIUM) to hygiene (LOW) while leaving the prescriptive fix unchanged: extend the forbidden-substring sweep to every live consumer (gaze#439). Check the name-mismatch mechanism and shipping history before assigning regression-protection severity to a dead-code-removal coverage gap.
