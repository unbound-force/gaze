---
tag: test-quality
author: jay-flowers
category: pattern
created_at: 2026-12-05T22:26:49Z
identity: test-quality-20261205T222649-jay-flowers
tier: draft
as_of: "gaze@11f7fde45c82aeaab6a3ddeae33f56d15b741f99"
---

When a table-driven detection test covers a compound boolean condition (e.g. strings.Contains(s, "bun test") || strings.Contains(s, "bun --bun")), add a row that isolates each disjunct: a value matching only the second disjunct ("bun --bun run check" contains no "bun test" substring) fails when either disjunct is deleted, so the table pins the full condition rather than just its union. Pair it with rows pinning matching semantics that are observable behavior (case sensitivity: "Bun Test" falls through to the default runner). Where the contract is "the input is data, never interpreted or executed" (gaze SC-FR-001 literal-data), state in the test comment what the metacharacter rows do and do not prove: they pin the return value on metacharacter-laden scripts.test, while the non-execution guarantee is structural — the detection path contains no exec call (json.Unmarshal plus strings.Contains only) and cannot be proven by a behavioral row. Shipped example: TestDetectNodeRunner in internal/scaffold/ci_test.go (node-ci-runner-coverage).
