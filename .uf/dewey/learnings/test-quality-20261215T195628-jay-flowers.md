---
tag: test-quality
author: jay-flowers
category: pattern
created_at: 2026-12-15T19:56:28Z
identity: test-quality-20261215T195628-jay-flowers
tier: draft
as_of: "gaze@75d9f6dc16ad411e7c55834a1cfb36ace8e752cd"
---

When a default-bump PR refactors a test assertion from a hardcoded literal to the constant it pins (gaze PR #541: TestRun_CI_UnparseableDirectiveFallsBack switched from `strings.Contains(s, "go-version: \"1.25\"")` to the `defaultGoVersion` constant), the refactor is sound only while at least one hardcoded literal still pins the constant's VALUE — a constant-referencing assertion verifies plumbing, not value. In gaze the surviving authoritative pin is TestParseGoModVersion's three fallback rows (wantVersion: "1.27" hardcoded); locate the surviving pin before approving such a refactor, because if none survives the bump is unverified and future bumps drift with zero test failures. Cross-file mirrors compound this: the reusable-workflow go-version default, the scaffold defaultGoVersion fallback const, and the install-canary setup-go pin must move together, but individual per-site pins do not catch one-sided bumps — GOTOOLCHAIN=auto silently forwards a stale toolchain so every existing check stays green. A parity test that renders the scaffold fallback and compares it to the parsed reusable-workflow default (and pins the canary value) is the only guard that fails on drift; the repo's version-pinning-20261211 learning already tracks this as a follow-up.
