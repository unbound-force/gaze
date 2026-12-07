---
tag: test-quality
author: jay-flowers
category: pattern
created_at: 2026-12-07T04:52:02Z
identity: test-quality-20261207T045202-jay-flowers
tier: draft
as_of: "gaze@dab9161ba6bbebf2c7ea284b42142ec3cabec9b6"
---

Last-write-wins map joins silently conflate entities that share a composite key — observed in gaze issue #473, where joining per-function coverage to complexity on (file, start_line) gave every same-line function (routine in TypeScript/JavaScript analyzer input, e.g. rows.filter((r) => r.active).map((r) => r.id)) whichever coverage entry the provider emitted last, and same-basename files cross-contaminated through the basename index. When auditing or fixing such a join: (1) key on every identity datum both sides already carry (the function name existed unused on both sides); (2) gate weaker positional fallbacks on exactly-one-entry counts so ambiguous keys refuse deterministically to the conservative result (0%) instead of resolving to an arbitrary neighbor; and (3) pin order independence by running every regression table against both the original and the fully reversed input order — last-write-wins bugs are emission-order-dependent, so a single-order test can pass against the broken join under one emission order. Pair the join-level tables with one end-to-end test through mock providers under both emission orders to catch propagation into derived metrics (CRAP, fix strategies) that join-level unit tests miss.
