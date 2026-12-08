---
tag: structural-entropy
author: jay-flowers
category: gotcha
created_at: 2026-12-07T00:01:27Z
identity: structural-entropy-20261207T000127-jay-flowers
tier: draft
as_of: "gaze@dab9161ba6bbebf2c7ea284b42142ec3cabec9b6"
---

Specs-mode dependency-invariant audit: when a design claims a package "gains no internal dependency" or "stays a zero-internal-dependency leaf", grep the planned helper bodies in tasks.md for internal/* calls before accepting the claim — the invariant and the helper specification are written in different passes and can contradict each other. Caught in analyzer-wide-exclude-globs iteration 2: task 3.3 specified loader.FilterExcludedPackages calling pathmatch.Excluded while design D4, tasks 3.3/8.4, proposal.md, and data-model.md all asserted loader stays zero-internal-dependency (loader.go's import block today: stdlib, charmbracelet/log, x/tools/go/packages only — the pathmatch edge would be its first internal import). The planned edge was itself sound (downward to a stdlib-only leaf, no cycle, no inversion); the defect was the absolute invariant, which the constitution-alignment verification task (8.4) would have falsely certified as PASS. Fix pattern: scope dependency invariants to the layering intent ("no upward edge; only internal dependency is the stdlib-only <leaf> package") rather than absolute zero-counts, and verify each invariant against the package's current import block plus every call named in the planned helper body.
