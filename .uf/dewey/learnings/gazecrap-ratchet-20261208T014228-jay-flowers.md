---
tag: gazecrap-ratchet
author: jay-flowers
category: gotcha
created_at: 2026-12-08T01:42:28Z
identity: gazecrap-ratchet-20261208T014228-jay-flowers
tier: draft
as_of: "gaze@cdc8f53f8eb0058fb5e23d8f335dfd9f4a56d38f"
---

At 100% contract coverage a function's GazeCRAP collapses to its cyclomatic complexity (CRAP = complexity^2 * (1-coverage)^3 + complexity), so once contract coverage is maxed, additional tests cannot lower the score and every added branch raises it one-for-one. On gaze PR 479 the exclude-validation loop raised config.Load complexity 14 -> 16, flooring GazeCRAP at 16 against the threshold 15 and breaching the dogfood GazeCRAPload ratchet 6 -> 7 on the Go 1.24 CI leg while Go 1.25 stayed at 6 — the same tree can measure differently per toolchain leg, so coverage-dependent ratchets must be checked on every matrix leg, not just the newest. The remedy was decomposition (extract validateExclude/applyDocScanTimeout, complexity back to 14), never threshold adjustment and never more tests: coverage work on a fully-covered function is exhausted. The extracted helpers' GoDoc now records this rationale in-repo (internal/config/config.go).
