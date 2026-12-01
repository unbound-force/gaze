---
tag: spec-authoring
author: jay-flowers
category: context
created_at: 2026-12-01T08:19:49Z
identity: spec-authoring-20261201T081949-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

OpenSpec delta specs must carry stable requirement identifiers: each requirement gets a capability-prefixed FR id in its body, and the delta opens with an allocation header recording the allocated FR range, the range reserved for future changes of the same capability, and where sibling capabilities' requirements live (meta-prompt pack MP-002/MP-014). Without them, test tasks can only cite design decisions or prose requirement names, and test-to-requirement traceability degrades to name matching. gaze's skip-ci-learnings-only-prs delta (CIW-FR-001..006 allocation header) is the in-repo template.
