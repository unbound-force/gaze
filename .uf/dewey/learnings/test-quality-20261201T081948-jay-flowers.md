---
tag: test-quality
author: jay-flowers
category: gotcha
created_at: 2026-12-01T08:19:48Z
identity: test-quality-20261201T081948-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

A repeated-invocation byte-identity test only catches Go map-iteration nondeterminism when the fixture actually forces the randomized path: the iterated map needs at least two keys (or the sort needs a genuine tie). A fixture whose tests all resolve to a single target iterates a one-key map deterministically, so the test stays green under the buggy code. Likewise, per-index ownership assertions resolved through an ID→owner lookup verify attribution but accept any element order — pair them with an explicit canonical-order expectation so a regression cannot hide behind "still deterministic, differently."
