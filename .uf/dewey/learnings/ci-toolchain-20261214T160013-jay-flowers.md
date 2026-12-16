---
tag: ci-toolchain
author: jay-flowers
category: gotcha
created_at: 2026-12-14T16:00:13Z
identity: ci-toolchain-20261214T160013-jay-flowers
tier: draft
as_of: "gaze@f218c454dd8c95caa2d50f22415b8ffb152dbe3f"
---

Bumping the MegaLinter flavor pin until its bundled golangci-lint is "built with Go >= the new floor" does not clear a go.mod floor bump: the binding constraint is the image's container go toolchain, which has GOTOOLCHAIN=local compiled into the go binary itself (not image ENV, not a go env -w file). On gaze PR #492 head 54e900c, MegaLinter v9.4.0's golangci-lint 2.10.1 clears the config check but its go/packages loader still fails with "go: go.mod requires go >= 1.26.0 (running go 1.25.7; GOTOOLCHAIN=local)" — zero lint findings, toolchain capability only. Working remedy (verified in learning/ci-cd-20261214T093346-jay-flowers): set GOTOOLCHAIN: auto on the megalinter step's env block — the GitHub Actions runner forwards step-level env into the docker run, the env var overrides the compiled default (Go precedence: env var > go env file > compiled default), and go switches to the go.mod-pinned toolchain; pin the wiring with a TestCIWorkflow_* test. Alternative: an image whose container go >= the floor. Refines the prescription in learning/ci-toolchain-20261211T141913-jay-flowers, whose observed v9.3.0 failure mode (config-load "built with" error) differs from the loader failure v9.4.0 exhibits — check the image's container go version and GOTOOLCHAIN mode, not the linter's build version.
