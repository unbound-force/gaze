---
tag: review-council
author: jay-flowers
category: context
created_at: 2026-12-24T21:33:58Z
identity: review-council-20261224T213358-jay-flowers
tier: draft
as_of: "gaze@74fc3f19ad380175a8f9a3735f0679550c099658"
---

Re-running every CI-equivalent check fresh in soft-gate mode before council dispatch (release guard scripts, go build, unit -short -race, e2e self-check, golangci-lint, gaze dogfood thresholds) costs ~20 minutes and gives reviewers a verifiable PASS table; labeling the gaze report's top offenders as pre-existing (walkExpr CRAP 120.7 in internal/cognitive, LoadModule 25% line coverage — both outside the diff) stops reviewers from chasing out-of-diff hotspots. Result here: 6/6 reviewers APPROVE, 0 findings, 0 fix-loop iterations.
