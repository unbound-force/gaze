---
tag: ci-scaffold
author: jay-flowers
category: gotcha
created_at: 2026-12-28T01:54:38Z
identity: ci-scaffold-20261228T015438-jay-flowers
tier: draft
as_of: "unbound-force/gaze@a826bc4154da44e7fdc431cec417dba29e96a12b"
evidence:
  - ".uf/artifacts/dispatch/9af9334a-4fdf-46dc-881a-394991c394f0.json"
  - "internal/scaffold/scaffold.go:1303"
  - "https://github.com/unbound-force/gaze/pull/564"
---

When a scaffolded CI workflow is guaranteed to fail for some variants (gaze init --ci's Bun and node:test gate templates exit 'cannot measure' until external-analyzer lcov coverage support ships), the scaffold's console next-steps guidance must be variant-aware. Printing 'Nothing to configure' and 'make the Gaze Gate check required' for a gate that cannot pass bricks consumer PR flows the moment the check is made required; the guidance branch should consult the same per-variant capability check that selects the template, and lcov-blocked variants should get a warning (or no 'make required' line) instead.
