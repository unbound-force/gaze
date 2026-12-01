---
tag: resilience
author: jay-flowers
category: pattern
created_at: 2026-12-01T04:27:28Z
identity: resilience-20261201T042728-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

Fixing map-iteration nondeterminism requires total ordering at every level: sorting the unioned effect list alone is insufficient if report-level and worst-tests sorts retain unstable ties. External-analyzer specs that add per-gap attribution on parallel slices (Gaps/GapHints/GapTargets) should carry an explicit escaping requirement for HTML/markdown renderers and a resilience scenario for malformed analyzer payloads (duplicate IDs, empty owners, length mismatch) to preserve CI-gate availability.
