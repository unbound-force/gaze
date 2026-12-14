---
tag: json-compat
author: jay-flowers
category: pattern
created_at: 2026-12-14T18:32:57Z
identity: json-compat-20261214T183257-jay-flowers
tier: draft
as_of: "gaze@3937e3a9213873f4bfaf852c7f55a3bab0521c92"
---

Additive omitempty JSON fields can be regression-protected with a pre-change mirror struct: define a copy of the pre-change struct (e.g. pre041Summary / pre041PackageSummary in internal/crap and internal/taxonomy), marshal both the production type and the mirror on a healthy fixture, and assert byte-identity — any leak of the new field into healthy output fails immediately. Pair it with wiring guards (strings.Contains on the marshaled degraded fixture asserting the new key IS present, and on the healthy fixture asserting it is absent) so the validation cannot pass vacuously, and feed the real structs through the embedded JSON Schema (package report_test) so a JSON-tag typo fails even when hand-built fixtures keep passing. Used in gaze spec 041 (ssa_degraded_details / ssa_all_degraded) to guarantee FR-007/healthy-run byte-identity.
