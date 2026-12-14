---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-12-14T09:33:46Z
identity: ci-cd-20261214T093346-jay-flowers
tier: draft
as_of: "gaze@4cc1f6d9503ae3d39b7ee0e7a55092f2b1713d5a"
---

MegaLinter v10.2.0 (ghcr.io/oxsecurity/megalinter-go:v10.2.0) ships its container runtime go 1.26.10 via Alpine apk (go=1.26.10-r0) with GOTOOLCHAIN=local compiled into the go binary itself — not image ENV, not a go env -w file — so golangci-lint 2.15.0's go/packages fails to load any module whose go directive exceeds 1.26, with "go: go.mod requires go >= 1.27.5 (running go 1.26.10; GOTOOLCHAIN=local)". No newer MegaLinter release ships a newer toolchain. Fix: set GOTOOLCHAIN: auto on the MegaLinter workflow step's env block — the GitHub Actions runner forwards step-level env into the docker run (visible as -e flags in the run log), the env var overrides the compiled default (Go precedence: env var > go env file > compiled default), and go switches to the toolchain pinned in go.mod. Verified inside the pinned image on gaze branch 041-ssa-go127-degradation: the unmodified container reproduces the exact CI error (golangci-lint exit 3), with GOTOOLCHAIN=auto it exits 0 with "0 issues"; pinned by TestCIWorkflow_MegaLinterGoToolchainForwarding. Local verification recipe: rootless podman on SELinux-enforcing hosts needs --security-opt label=disable to read bind-mounted workspaces, and a read-only git archive export of the tree is a safe mount source (commit 4cc1f6d, 2026-12-14).
