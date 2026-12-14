---
tag: test-quality
author: jay-flowers
category: gotcha
created_at: 2026-12-14T07:13:07Z
identity: test-quality-20261214T071307-jay-flowers
tier: draft
as_of: "gaze@9bd33059b96a410f3c0eb3cd3bb5e15f8ddb69c5"
---

Divergent fixtures for authority invariants: when a repair/normalization function documents that one list is the "alignment authority" over a companion list (e.g. packages[i] authoritative over details[i].Package), every test fixture where the two lists agree at position i is vacuous for that invariant — it cannot distinguish "copy the entry verbatim" from "take the field from the authority." Observed in gaze's internal/crap alignDegradedDetails: six tests, all with agreeing fixtures, while the documented "same package at position i" invariant was unenforced for the mismatched shape. Always include at least one fixture where the non-authority field disagrees at the same index, pinning which behavior wins.
