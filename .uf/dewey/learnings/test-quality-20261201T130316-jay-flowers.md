---
tag: test-quality
author: jay-flowers
category: gotcha
created_at: 2026-12-01T13:03:16Z
identity: test-quality-20261201T130316-jay-flowers
tier: draft
as_of: "gaze@749df74a4d59844a64ef5558e8ec8f9065d9b19d"
---

Deriving an expected value in a test helper from the same selector the code under test uses is circular and can pass while the selector is wrong. In gaze's ci_test.go, assertVersionGuidance(t, err, minWorkflowTagForVariant(tt.variant)) computes the expected floor text with the very function under test, so a broken selector would not fail that helper. The circle is broken by two compensations worth copying: (1) other table rows behaviorally pin the value (inputs at/above/below each floor accepted or rejected with wantErr, so a wrong selector flips outcomes), and (2) at least one exact-literal assertion (TestResolveGazeVersion_VariantErrorMessages pins byte-identical error text with hard-coded "v2.3.0"/"v2.7.0" strings). Reviewers should look for selector-derived expectations and verify a literal or behavioral pin exists elsewhere before trusting green tests.
