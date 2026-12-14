---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-12-14T18:32:54Z
identity: ci-cd-20261214T183254-jay-flowers
tier: draft
as_of: "gaze@3937e3a9213873f4bfaf852c7f55a3bab0521c92"
---

When raising a Go module's `go` directive (e.g. 1.25 → 1.27.5), the build matrix must move in lockstep with the tool's declared requirement, but the reusable-workflow `go-version` default, the install-canary Go pin, and any consumer-facing toolchain defaults are separate knobs that are easy to forget. Leaving them stale works only because GOTOOLCHAIN=auto silently forwards — which adds a hidden toolchain download on every consumer/canary run and breaks consumers running GOTOOLCHAIN=local (the exact failure the docs warn about). Bump the workflow/toolchain defaults to match the new requirement, or document the deliberate backward-compat rationale in the workflow file itself, not only in the guide.
