---
tag: ci-workflow
author: jay-flowers
category: pattern
created_at: 2026-12-02T20:56:18Z
identity: ci-workflow-20261202T205618-jay-flowers
tier: draft
as_of: "gaze@bbca41063eb92cf8746e281a6a36f15d527722f3"
---

To test GitHub Actions `run:` step shell logic, execute the real script instead of substring-pinning the YAML: parse the workflow file, extract the step's `run:` text, run it via `bash` with a stub target binary first on `PATH` that records its argv to a temp file, and assert on the recorded arguments. Substring pins cannot catch a guard whose semantics are wrong — in unbound-force/gaze #458 the `[ -n ... ]` threshold guards shipped alongside a comment claiming unset number inputs render as empty strings, and the substring pins kept passing. Precedents: TestCIWorkflow_CIOKTruthTable and TestCIWorkflow_ReusableThresholdGuards in cmd/gaze/ci_workflow_test.go. Details that make the pattern robust: remove the argv file before each case so a non-invocation fails loudly; prepend the stub directory to PATH (Go's exec dedups cmd.Env with last-wins); set every env var the step's env block maps, and precheck that the mapping exists so a renamed variable fails the test rather than silently passing.
