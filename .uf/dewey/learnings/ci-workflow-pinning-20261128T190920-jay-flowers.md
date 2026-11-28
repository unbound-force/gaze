---
tag: ci-workflow-pinning
author: jay-flowers
category: pattern
created_at: 2026-11-28T19:09:20Z
identity: ci-workflow-pinning-20261128T190920-jay-flowers
tier: draft
as_of: "gaze@839361a2a3ee490716fc12a32cfafd190ea79aac"
---

In-repo drift guards that pin reusable-workflow SHAs generally regex-match the SHA only (e.g. `pr-scope.yml@[0-9a-f]{40}`) and deliberately ignore the trailing version comment, so a comment-only pin-version update (SHA unchanged) cannot break `TestCIWorkflow_ScopeJobWiring` and is a safe zero-risk CI change. The corollary: comment-vs-tag accuracy (CI-003) is outside what the drift guard can enforce and must be verified out-of-band (git ls-remote / gh api) when reviewing such a PR.
