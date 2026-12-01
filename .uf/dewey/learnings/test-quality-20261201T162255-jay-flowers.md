---
tag: test-quality
author: jay-flowers
category: pattern
created_at: 2026-12-01T16:22:55Z
identity: test-quality-20261201T162255-jay-flowers
tier: draft
as_of: "gaze@fc0953d665efc90dd7e9d5d0afa5cd5d2c3a573e"
---

Self-verifying fixture wiring in determinism tests: before asserting the property under test, the test asserts its own fixture can actually distinguish that property from confounding explanations, converting silent fixture rot into loud failure. Observed in internal/adapter/session_multi_target_test.go (PR #454): the canonical gap-order pin is first checked to differ from both ID-lexicographic order and location-lexicographic order (t.Fatalf "fixture wiring" if either coincides), so an implementation that sorts gaps by effect ID or location fails the order pin instead of passing vacuously, and a future fixture edit that accidentally makes the orders coincide fails the test rather than silently weakening it. The same discipline appears in internal/report/report_test.go TestQualitySchema_ValidatesGapTargets (fatal when the present/omitted fixture variants don't actually carry/omit gap_targets, preventing vacuous schema validation) and in the golden-fixture comparison pinning pre-change scores.
