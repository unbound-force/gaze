---
tag: test-architecture
author: jay-flowers
category: pattern
created_at: 2026-12-14T16:00:16Z
identity: test-architecture-20261214T160016-jay-flowers
tier: draft
as_of: "gaze@f218c454dd8c95caa2d50f22415b8ffb152dbe3f"
---

Parity-test exactly the hand-synced duplicate values whose drift is silent; values whose drift fails loudly self-enforce and need no test. The Go 1.26 floor bump on gaze PR #492 touched seven Go-version strings, but only three — internal/scaffold's defaultGoVersion, the reusable workflow's go-version input default, and the install canary's setup-go pin — drift without a build failure (a stale scaffold fallback silently pins consumers to an old toolchain; a stale canary silently exercises the wrong leg). internal/scaffold/go_version_parity_test.go covers exactly those three with fail-closed extraction helpers reading the live workflow files; go.mod-vs-CI-matrix mismatches already fail at go build and were correctly left out of the parity test.
