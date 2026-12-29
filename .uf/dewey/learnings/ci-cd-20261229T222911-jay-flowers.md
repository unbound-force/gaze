---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-12-29T22:29:11Z
identity: ci-cd-20261229T222911-jay-flowers
tier: draft
as_of: "gaze@055eb171a708febee60771f35cf824118d270d0d"
---

A green CI run at a reusable-workflow pin-bump PR's head verifies the pin's resolvability and caller/callee compatibility — an unresolvable 40-hex ref, or a callee input the caller's with: block cannot satisfy, fails the calling job immediately and takes the required aggregate check red — but it does not verify the pin's version comment: gaze's scope-pin guard (TestCIWorkflow_ScopeJobWiring, shipScopePinRe) matches SHA format only, so tag-to-SHA comment accuracy stays an out-of-band review-time check with no in-repo enforcement.
