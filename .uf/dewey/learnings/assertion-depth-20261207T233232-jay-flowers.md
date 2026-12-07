---
tag: assertion-depth
author: jay-flowers
category: pattern
created_at: 2026-12-07T23:32:32Z
identity: assertion-depth-20261207T233232-jay-flowers
tier: draft
as_of: "gaze@0e3a57a881e1f5347a80cf255a7d2a036cd49061"
---

When a spec scenario enumerates multiple observable outcomes, the regression test must assert every enumerated metric, not a representative subset. On unbound-force/gaze PR #479 (openspec/changes/analyzer-exclude-globs), the scenario read "TotalFunctions, CRAPload and GazeCRAPload MUST count only it" but the test asserted only TotalFunctions and CRAPload — and GazeCRAPload was exactly the metric that regressed in the dogfood CI gate. The unasserted clause of an acceptance scenario is where the next regression lands; enumerate the scenario's MUSTs against the test's assertions and close every gap (here: stub the contract-coverage input so GazeCRAPload is computable and pin it).
