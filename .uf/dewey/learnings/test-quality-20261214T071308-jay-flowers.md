---
tag: test-quality
author: jay-flowers
category: pattern
created_at: 2026-12-14T07:13:08Z
identity: test-quality-20261214T071308-jay-flowers
tier: draft
as_of: "gaze@9bd33059b96a410f3c0eb3cd3bb5e15f8ddb69c5"
---

Anti-vacuous fixture wiring guards: before asserting that a marshaled document validates against a schema or contract, first assert the fixture actually carries the key under test (e.g. if !strings.Contains(wiringJSON, `"ssa_all_degraded"`) { t.Fatalf(...) }), and conversely that a healthy fixture omits it. This pattern — used in gaze's spec-041 schema tests (internal/report/degraded_struct_schema_test.go, report_test.go) — turns silent JSON-tag typos and omitempty mistakes into loud fixture failures instead of vacuous green validations.
