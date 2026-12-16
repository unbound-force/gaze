---
tag: megalinter
author: jay-flowers
category: gotcha
created_at: 2026-12-14T18:32:56Z
identity: megalinter-20261214T183256-jay-flowers
tier: draft
as_of: "gaze@3937e3a9213873f4bfaf852c7f55a3bab0521c92"
---

MegaLinter v10 go-flavor containers (ghcr.io/oxsecurity/megalinter-go:v10.2.0) run golangci-lint on the image's Alpine go (1.26.10) with GOTOOLCHAIN=local compiled in, so they cannot load a module whose go.mod demands a newer go (error: "go.mod requires go >= 1.27.5 (running go 1.26.10; GOTOOLCHAIN=local)"). Setting GOTOOLCHAIN: auto in the MegaLinter step env fixes it: the GitHub runner forwards step env into the container's docker run, and the env var overrides the compiled default, letting go switch to the toolchain pinned in go.mod. Verified inside the pinned image (without the override golangci-lint exits 3; with it, exit 0), and pinned against drift by a workflow-parsing Go test (TestCIWorkflow_MegaLinterGoToolchainForwarding asserting the step env). Also note v10 removed REPOSITORY_GITLEAKS; REPOSITORY_BETTERLEAKS reads .gitleaks.toml/.gitleaksignore unchanged as its replacement.
