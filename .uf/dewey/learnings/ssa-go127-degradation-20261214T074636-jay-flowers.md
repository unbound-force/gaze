---
tag: ssa-go127-degradation
author: jay-flowers
category: pattern
created_at: 2026-12-14T07:46:36Z
identity: ssa-go127-degradation-20261214T074636-jay-flowers
tier: draft
as_of: "gaze@7954a05dbfc11041cb27ea6b8c8c3975ee1bbf9a"
---

Review-council compliance findings can be false negatives about compliance but true positives about evidence. In spec 041's code-review iteration 1 (gaze #501), the curator flagged "no unbound-force/website docs issue is evidenced" (HIGH) because the reviewer persona had no gh access — the issue (website#675) actually existed, filed during T038. But the finding still exposed a real gap: the AGENTS.md Recent Changes entry never cited it, unlike every prior user-facing change (#473→website#538, #448→website#497). Pattern: before writing a fix for a gate-compliance finding, verify with the authoritative tool (gh issue view/list) — if the gate is satisfied, the fix is to reference the evidence where the convention expects it, not to re-do the work. This converts the review round from a rework loop into a one-line documentation fix.
