---
tag: ssa-go127-degradation
author: jay-flowers
category: gotcha
created_at: 2026-12-14T07:46:34Z
identity: ssa-go127-degradation-20261214T074634-jay-flowers
tier: draft
as_of: "gaze@7954a05dbfc11041cb27ea6b8c8c3975ee1bbf9a"
---

gaze's go/packages load probes the PATH `go` binary's ReleaseTags with `GO111MODULE=off`, which BYPASSES GOTOOLCHAIN forwarding — so a stale exported GOROOT or a PATH toolchain older than the module's `go` directive silently degrades SSA on every package (contract coverage collapses to 0% with per-package warnings), while everything else looks green. When running `gaze report`/threshold checks for a module whose directive exceeds the host toolchain, use a sanitized environment: `env -i HOME=$HOME PATH=/home/jflowers/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.linux-amd64/bin:/usr/bin:/bin <cmd>` (PATH pinned to the directive's toolchain, no inherited GOROOT). A raw-shell threshold-check failure that PASSES in the sanitized env is environmental, never branch-caused — classify it in the phase inventory rather than entering the fix loop. Observed throughout spec 041 (ssa-go127-degradation, gaze #501): phases 4 and 7 inventories both carried this entry, and the CI-faithful configuration (actions/setup-go go-version 1.27 + go.mod 1.27.5) matches the sanitized env.
