---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-12-15T17:45:05Z
identity: ci-cd-20261215T174505-jay-flowers
tier: draft
as_of: "gaze@f604f068de8443174e2731c1238e75b6803cae19"
---

When a GitHub Actions reusable workflow installs a Go CLI via `go install module@tag` using a setup-go version older than the module's `go` directive, GOTOOLCHAIN=auto silently forwards the build — the install succeeds and CI stays green — while the PATH go binary stays at the older version. A green install proves nothing about runtime toolchain alignment: go/packages probes the PATH go's ReleaseTags with GO111MODULE=off, bypassing the forward, so analysis tools loading the caller's project can type-check the stdlib at the older version and degrade (gaze's ssa-go127-degradation incident, a downstream consumer's CI run 49132160834). When auditing a default-install bump that crosses a go-directive boundary, compare the installed module's directive against the workflow's setup-go pin explicitly rather than trusting the green install; gaze documents the consumer-facing contract in ci-integration.md "Requirements and limitations" and mirrors the default toolchain in install-canary.yml so the forwarding path is exercised daily.
