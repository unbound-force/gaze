---
tag: test-architecture
author: jay-flowers
category: pattern
created_at: 2026-12-14T16:00:15Z
identity: test-architecture-20261214T160015-jay-flowers
tier: draft
as_of: "gaze@f218c454dd8c95caa2d50f22415b8ffb152dbe3f"
---

Deriving expected values from the live source-of-truth file (two-sided linkage) turns silent cross-file drift into a test failure. cmd/gaze/ci_workflow_test.go's expectedCICheckNames derives release.yml's ci_checks list from test.yml's unit-and-integration job name template plus strategy.matrix.go-version, and mega-linter.yml's megalinter job name — so a job rename or Go-matrix change that skips release.yml fails release_workflow_test.go with the derived want list in the error message, instead of shipping a release preflight that references nonexistent CI checks. Two implementation details that make it sound: the static expectation map must exclude the derived key (the filteredWith filter in release_workflow_test.go) or it re-pins the value one-sidedly, and the extraction helpers fail closed with t.Fatalf naming the file and missing field when the workflow structure changes. Prefer this pattern over one-sided static pins whenever two files must carry the same value.
