---
tag: test-quality
author: jay-flowers
category: gotcha
created_at: 2026-12-01T09:06:40Z
identity: test-quality-20261201T090640-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

A determinism test that compares output across repeated invocations cannot catch a value change that is itself deterministic. "Scores unchanged" guarantees need an independent oracle — hand-derived expected values or goldens captured at the merge-base (pre-change) commit — and the oracle's provenance must be pinned in the plan or task. If left unspecified, implementers naturally capture goldens from the post-change build, and the safety assertion false-passes: it would match even the altered scores. Byte-identity across iterations pins order stability, not value stability.
