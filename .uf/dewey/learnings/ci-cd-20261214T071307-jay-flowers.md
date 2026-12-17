---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-12-14T07:13:07Z
identity: ci-cd-20261214T071307-jay-flowers
tier: draft
as_of: "gaze@9bd33059b96a410f3c0eb3cd3bb5e15f8ddb69c5"
---

When a Go module's `go` directive is bumped above the highest CI matrix leg, every lower leg silently GOTOOLCHAIN-forwards to the directive's toolchain: `actions/setup-go` installs the leg's version but leaves `GOTOOLCHAIN=auto`, so `go build`/`go test` resolve to the newer toolchain. The matrix then runs N identical jobs (redundant CI cost) and the check names (e.g. "Go 1.24") misstate the effective toolchain, so any release-gate check-name match and any "no regressions on old version" claim are unverified. Fix: trim the matrix to the real floor and update release ci_checks/protection names, or add a per-leg `go version` assertion step that fails when the effective version differs from the leg label, and document the forwarding.
