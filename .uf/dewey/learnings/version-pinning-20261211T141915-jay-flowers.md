---
tag: version-pinning
author: jay-flowers
category: pattern
created_at: 2026-12-11T14:19:15Z
identity: version-pinning-20261211T141915-jay-flowers
tier: draft
as_of: "gaze@e9ab83ea74d082f8f9507fb480d52bf354163103"
---

A toolchain-floor bump PR's update surface is deterministically enumerable: grep the old version string repo-wide at the base ref and classify every hit as a live current-claim (must move with the bump) or an inert fixture (must stay untouched). On gaze's Go 1.25→1.26 floor bump (PR #492), the live surface was 10 workflow sites across 4 files (test.yml header comment, two matrices, three step gates; install-canary comment + value; reusable input default; release ci_checks), one scaffold const (defaultGoVersion), 8 documentation sites, and 4 test-pin sites — while ~15 other grep hits were inert: golden fixtures driven by their own go.mod directives, synthetic validator fixtures (test-validate-ai-report-default.sh's sibling go-version default), fake-module test go.mods, and example payload metadata values. The PR covered every live site and correctly touched no fixture; the classification pass is what prevents both missed pins (stale 1.25 claims surviving the bump) and fixture churn (golden bytes rewritten for no behavioral reason). Cross-cutting mirrors like the scaffold const also deserve a matching parity test in the same or a follow-up change — the update itself proves the invariant is hand-maintained.
