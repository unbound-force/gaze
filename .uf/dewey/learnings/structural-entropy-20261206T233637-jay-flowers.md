---
tag: structural-entropy
author: jay-flowers
category: pattern
created_at: 2026-12-06T23:36:37Z
identity: structural-entropy-20261206T233637-jay-flowers
tier: draft
as_of: "gaze@dab9161ba6bbebf2c7ea284b42142ec3cabec9b6"
---

Tests that exercise internal/crap through internal/provider/mockprovider must live in an external test package (package crap_test): mockprovider imports internal/crap to implement its provider interfaces (mock.go), so an internal test file (package crap) importing mockprovider would form an import cycle. External _test packages cannot be imported by any package, so the edge crap_test → mockprovider → crap is acyclic by construction in Go's package graph. The crap-coverage-join-collision change (design D4, task 2.7: internal/crap/join_collision_test.go) relies on this pattern and is mockprovider's first in-repo consumer (verified at base dab9161: the only import of provider/mockprovider in the repo is the package's own external test). Per learning structural-entropy-20261109T231639-jay-flowers, test-file imports do not enter the non-test import union that predicts ΔCe, so this new test-only edge is also invisible to vibe-check's coupling metrics.
