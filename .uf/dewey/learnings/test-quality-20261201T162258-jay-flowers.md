---
tag: test-quality
author: jay-flowers
category: pattern
created_at: 2026-12-01T16:22:58Z
identity: test-quality-20261201T162258-jay-flowers
tier: draft
as_of: "gaze@fc0953d665efc90dd7e9d5d0afa5cd5d2c3a573e"
---

Dual-layer determinism verification for map-iteration-order bugs: an in-process repetition layer (BuildQualityFromMappings invoked 25 times in one process, asserting byte-identical JSON each time) plus a cross-process layer (5 sessions, each a fresh analyzer subprocess through the full protocol path, asserting byte-identical JSON against the first session). The in-process layer catches Go map-iteration randomization cheaply; the cross-process layer catches order or content dependence on per-process state that in-process repetition cannot see. Observed in internal/adapter/quality_determinism_test.go and internal/adapter/session_multi_target_test.go (PR #454), where the session layer carries the TC-011 subprocess isolation guards (testing.Short skip, GAZE_COVERAGE_RUN recursion guard, t.TempDir).
