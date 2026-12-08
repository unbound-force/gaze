---
tag: gaze
author: jay-flowers
category: gotcha
created_at: 2026-12-08T01:14:54Z
identity: gaze-20261208T011454-jay-flowers
tier: draft
as_of: "gaze@cdc8f53f8eb0058fb5e23d8f335dfd9f4a56d38f"
evidence:
  - ".uf/artifacts/dispatch/06f97f2d-58ab-4ff1-9f04-0a034da0414d.json"
  - "internal/config/config.go"
  - ".github/workflows/test.yml"
---

GazeCRAP floors at cyclomatic complexity, so a fully-covered function can still breach the dogfood GazeCRAPload gate when inlined validation grows its complexity — coverage cannot compensate. In analyzer-exclude-globs, config.Load's exclude-validation loop raised its complexity 14→16, pushing dogfood GazeCRAPload 6→7 on the Go 1.24 CI leg at 100% line coverage. Extracting validateExclude and applyDocScanTimeout as named helpers (Load back to 14, helpers at 3) with direct table-driven tests restored the gate. When the GazeCRAPload gate fails on a well-covered function, decompose the function rather than add tests — and never adjust the threshold.
