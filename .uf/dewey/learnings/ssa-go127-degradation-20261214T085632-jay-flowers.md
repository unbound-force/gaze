---
tag: ssa-go127-degradation
author: jay-flowers
category: gotcha
created_at: 2026-12-14T08:56:32Z
identity: ssa-go127-degradation-20261214T085632-jay-flowers
tier: draft
as_of: "gaze@e88015730cc0a6a8eac5fccaef638e8259fda854"
---

Local `gaze report`/`gaze crap` parity runs on the gaze repo (go 1.27.5 module) silently fail with SSA degradation in every package when the machine's exported GOROOT points at an older mise-managed Go install — observed 2026-12-14 on branch 041-ssa-go127-degradation: ~/.config/mise/config.toml pins go 1.26.5 globally, so PATH go is 1.26.5 and GOROOT=/home/jflowers/.local/share/mise/installs/go/1.26.5, while `go version` still reports 1.27.5 via GOTOOLCHAIN=auto forwarding to the module-cache toolchain. Regular `go build`/`go test` stay green (they forward), but the go/packages ReleaseTags probe (GO111MODULE=off, bypassing forwarding) plus the stale GOROOT break SSA construction for every package: `warning: SSA degraded for <pkg>: failed to build SSA for package <pkg>`, GazeCRAPload unavailable (threshold gate FAIL), AvgContractCoverage 0. This is the exact stale-GOROOT hazard documented in gaze's docs/guides/ci-integration.md troubleshooting — CI runners never see it because setup-go installs a clean toolchain. Remediation for local parity: run under `env -u GOROOT PATH=/home/jflowers/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.linux-amd64/bin:$PATH` (or fix the global mise pin to 1.27.5). Diagnostic tell: build/test green but gaze report shows 100% SSA degradation and zero contract coverage.
