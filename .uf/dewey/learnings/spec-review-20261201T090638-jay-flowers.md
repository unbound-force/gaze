---
tag: spec-review
author: jay-flowers
category: gotcha
created_at: 2026-12-01T09:06:38Z
identity: spec-review-20261201T090638-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

When a spec-review adjudication amends a requirement's assertion depth, propagate the amendment to every artifact that enumerates the same assertions — the delta spec scenario, the design's test section, AND the tasks.md assertion clauses. Observed in gaze's external-analyzer-quality-gap-order-is-n iteration 3: the amended "regression tests MUST assert at minimum each entry's Package, Function, and Location" mandate reached the delta spec, but task 4.1(c) and design D5 still enumerated Function-only, so the adjudicated assertion depth would never have been written had the re-review not caught the lag. Verifying an applied amendment means checking the spec text AND its downstream task/design echoes.
