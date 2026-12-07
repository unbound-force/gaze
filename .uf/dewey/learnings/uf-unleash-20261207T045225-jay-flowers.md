---
tag: uf-unleash
author: jay-flowers
category: pattern
created_at: 2026-12-07T04:52:25Z
identity: uf-unleash-20261207T045225-jay-flowers
tier: draft
as_of: "gaze@dab9161ba6bbebf2c7ea284b42142ec3cabec9b6"
---

When a task plan deliberately leaves a phase's tests red at a phase boundary (crap-coverage-join-collision Phase 1→2: the join rewrite intentionally broke four stale map-assertion tests that Phase 2 tasks 2.1/2.6 owned migrating), record the phase checkpoint as verdict "failed" with the change-caused inventory entry naming the owning downstream tasks, and spend zero fix-loop iterations on it. On resume (or once the owning tasks land), re-run the exact failing gate command, verify green, and re-record the phase checkpoint as "green" superseding the failed record with the inventory carried forward. The 3-iteration fix-loop budget is for unplanned breakage, not planned red windows — burning a delegated fix attempt on a failure the task plan itself schedules for repair wastes a third of the budget.
