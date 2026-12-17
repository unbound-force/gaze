---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-12-15T19:56:26Z
identity: ci-cd-20261215T195626-jay-flowers
tier: draft
as_of: "gaze@75d9f6dc16ad411e7c55834a1cfb36ace8e752cd"
---

A toolchain-floor sweep classified by grepping workflow, doc, and test sites misses local toolchain pin files at the repo root. On gaze's reusable-workflow go-version default bump (1.25 → 1.27, PR #541), the live surface was updated completely — workflow input default, scaffold defaultGoVersion constant, install-canary pin plus its mirror comment, two test pins, two documentation claims — and the inert hits (validator self-test fixtures, spec archives, consumer-example toolchain choices, golden payload metadata) were correctly left untouched. Yet the repo-root `.go-version` file still pins 1.25.7, below the `go 1.27.5` module directive, and is not gitignored: local development keeps working only via GOTOOLCHAIN=auto forwarding (the hidden per-command toolchain download the docs warn about), and any GOTOOLCHAIN=local environment fails. Root toolchain pin files (`.go-version`, `.tool-versions`, `mise.toml`, `.tool-versions`) belong in the live-vs-inert classification whenever the go directive or a CI toolchain default moves.
