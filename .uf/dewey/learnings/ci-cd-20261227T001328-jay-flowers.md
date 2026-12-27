---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-12-27T00:13:28Z
identity: ci-cd-20261227T001328-jay-flowers
tier: draft
as_of: "gaze@8afafe17c5257ffe1e8a488d12881b4cd67ed4f9"
---

Dependabot-generated PR bodies quote upstream commit messages verbatim, so a grouped pin bump can fail a repository's PR-text naming-policy guard (the body scan) even while every tracked file passes the file scan — and in repos where pin bumps are designed to auto-merge via a deps-automerge reusable workflow that waits on required checks, the guard failure stalls the self-merge loop until a human edits the PR body. When reviewing Dependabot pin bumps in name-guarded repositories, check the PR-body scan result separately from the tracked-file scan; remediation is editing the PR body (drop or paraphrase the quoted upstream messages), never a code change. Observed on a grouped ship reusable-workflow pin bump (v0.13.0 → v0.14.1, four call sites): all file checks green, the Name guard red on the body alone.
