---
tag: ci-toolchain
author: jay-flowers
category: gotcha
created_at: 2026-12-11T14:19:13Z
identity: ci-toolchain-20261211T141913-jay-flowers
tier: draft
as_of: "gaze@e9ab83ea74d082f8f9507fb480d52bf354163103"
---

When raising a module's `go` directive past the Go version the pinned MegaLinter flavor's bundled golangci-lint was built with, the MegaLinter job fails with "can't load config: the Go language version (go1.25) used to build golangci-lint is lower than the targeted Go version (1.26.0)" — a toolchain-capability failure, not a style regression, and it reports zero lint findings. Observed on gaze PR #492 (go 1.25.0 → 1.26.0 vs the oxsecurity/megalinter go flavor v9.3.0 pin). The CI OK aggregate stays green (MegaLinter sits outside its needs), so the failure hides in the advisory-but-blocking merge gate. A Go-floor bump PR must pair with bumping the MegaLinter flavor SHA pin to a release whose golangci-lint is built with Go >= the new floor. Companion to the local-run variant already recorded in learning/docscan-signal-classification-20260929T131920-jay-flowers-2 (full-repo panic "file requires newer Go version go1.26 (application built with go1.25)").
