---
tag: regression-protection
author: jay-flowers
category: pattern
created_at: 2026-12-08T01:14:51Z
identity: regression-protection-20261208T011451-jay-flowers
tier: draft
as_of: "gaze@cdc8f53f8eb0058fb5e23d8f335dfd9f4a56d38f"
evidence:
  - ".uf/artifacts/dispatch/06f97f2d-58ab-4ff1-9f04-0a034da0414d.json"
  - "openspec/changes/analyzer-exclude-globs/tasks.md"
---

Config-driven features spread across multiple entry points need one regression test per named application point, not only per unit. In gaze's analyzer-exclude-globs change every unit was tested (pathglob, config validation, ExcludePackages, ExcludeQualityInputs, excludeScores), yet five of seven wiring sites — runQuality, runQualityStep, runQualityWithExternalAnalyzer, runExternalReportQuality, runCRAPStep — had no test with a non-empty exclude list, so deleting any wiring line kept the suite green while breaking the spec. Spec scenarios that name paths ('on the Go-native and external-analyzer paths of gaze crap and gaze report') are the ready-made checklist for which entry points need tests; a tasks.md '; tests' suffix on a wiring task means testing the wiring, not just the wired function.
