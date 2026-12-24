---
tag: gaze
author: jay-flowers
category: pattern
created_at: 2026-12-24T21:33:55Z
identity: gaze-20261224T213355-jay-flowers
tier: draft
as_of: "gaze@74fc3f19ad380175a8f9a3735f0679550c099658"
evidence:
  - "openspec/changes/analysis-root-argument/design.md"
---

As-if-cwd pattern for an analysis-root CLI flag: thread an explicit dir parameter through every cwd-bound entry point (packages.Config.Dir for go/packages, cmd.Dir for exec.Cmd, explicit paths for filesystem calls) instead of os.Chdir; gate every new behavior on an explicit-flag-set check so flag-omitted runs stay byte-identical; pin the equivalence contract (--analysis-root X ≡ run-in-X) with hermetic tests against a temp module rather than asserting plumbing. Applied across gaze report/crap/quality and the gaze-reporter agent (openspec/changes/analysis-root-argument, design D1/D3/D6/D8).
