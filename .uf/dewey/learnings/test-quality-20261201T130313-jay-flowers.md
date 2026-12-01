---
tag: test-quality
author: jay-flowers
category: pattern
created_at: 2026-12-01T13:03:13Z
identity: test-quality-20261201T130313-jay-flowers
tier: draft
as_of: "gaze@749df74a4d59844a64ef5558e8ec8f9065d9b19d"
---

When a shell test matrix asserts only exit codes (output discarded), construct each case so exactly one validation can fail: satisfy every other check's prerequisites in the fixture (e.g., for a multi-floor release validator, create the other floor's tag with the required workflow content) so the observed exit status is unambiguously attributable to the check under test. The gaze validate-workflow-floor matrix's "second-floor-below-tag" case proves the second floor declaration is parsed because the Go floor is fully satisfied — a validator that ignored minAnalyzerWorkflowTag would pass that run, so the exit-1 result can only come from the second declaration. This structural causality isolation substitutes for message-content assertions when the helper asserts exit status only.
