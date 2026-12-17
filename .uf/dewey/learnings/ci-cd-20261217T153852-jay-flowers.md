---
tag: ci-cd
author: jay-flowers
category: pattern
created_at: 2026-12-17T15:38:52Z
identity: ci-cd-20261217T153852-jay-flowers
tier: draft
as_of: "gaze@ae236f07b26256d5a12d6b74d941495c9d45db03"
---

A CI guard workflow added for regression containment needs its own pinning test in the same PR. Gaze's established machinery pins CI wiring with executable tests — TestCIWorkflow_EveryJobHasGateDecision loads test.yml and forces every job into an explicit gate decision (ci-ok needs or the [gaze-ai-report] advisory allowlist), the ci-ok needs set is pinned exactly, and validate-workflow-floor carries repository-invariant silent-skip containment assertions — but all of it covers only the workflow files those tests parse. A NEW standalone workflow file escapes the net entirely: no test forces a gate decision for it, pins its grep pattern (split-assembled so the file doesn't match itself), or locks its trigger set. The unpinned failure mode is silent under-enforcement — a dropped trigger, narrowed character class, or broken string assembly degrades the guard with no local signal, and since only the aggregate CI OK check is required by branch protection, the advisory red X cannot block the merge either. Fix shape, following the adjacent precedent: a test that loads the workflow file, asserts triggers, permissions, and the pinned checkout SHA, asserts the assembled pattern matches known variants (hyphen, underscore, space, no separator, mixed case) and does NOT match the workflow file's own bytes (self-match containment), and names the advisory gate decision explicitly so a future editor must touch the test to change it.
