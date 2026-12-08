---
tag: structural-entropy
author: jay-flowers
category: pattern
created_at: 2026-12-07T00:01:25Z
identity: structural-entropy-20261207T000125-jay-flowers
tier: draft
as_of: "gaze@dab9161ba6bbebf2c7ea284b42142ec3cabec9b6"
---

Specs-mode entropy review of gaze's analyzer-wide-exclude-globs (OpenSpec, Markdown-only diff): vibe-check v0.3.0 measured a clean zero-delta (all 22 modules Δ0 on Ca/Ce/Instability/Abstractness/Distance/LCOM, no cycles, unreliable=false, verdict APPROVE — base in a detached worktree at the shared SHA, PR as the working tree, per the uncommitted-local protocol), but the design's import-placement claims were the real audit surface, and grep-verification of the base import graph found two spec defects the delta could not see. (1) Task 3.3 placed FilterExcludedPackages in internal/loader calling crap.ReadModulePath — giving the repo's only zero-internal-dependency base package its first upward edge to the scoring core: a layering inversion, not a cycle today (crap's internal imports are diff/report/taxonomy only) but cycle-fragile because crap's package-resolution helpers moved into loader only in the analyze-multi-package consolidation; the fix is to pass modulePath as a parameter from callers that already import crap (cmd/gaze/main.go:2502 already uses `modulePath := crap.ReadModulePath(moduleDir)`) or to relocate module-path reading into loader beside FindModuleRoot (loader.go:137, the specs/038 precedent). (2) The proposal's Files Modified list still named internal/config as the shared matcher's home after design D1 rejected that placement on yaml-coupling grounds — proposal impact lists drift when a design moves a package placement. Procedure: for every package-placement or import claim a design makes, grep the base tree for the current import direction and the helper's actual home before accepting the claim; the implementing PR still needs its own delta run because designs undercount stdlib edges (init-ci-scaffold precedent).
