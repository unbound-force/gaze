---
tag: go-testing
author: jay-flowers
category: pattern
created_at: 2026-12-07T06:15:09Z
identity: go-testing-20261207T061509-jay-flowers
tier: draft
as_of: "gaze@f740f7b35dd3d4f3398280435958e172923e210c"
---

When mock providers import the package under test (internal/provider/mockprovider imports internal/crap), an Analyze-level end-to-end test cannot live in the internal test package without an import cycle. Placing it in an external test file (package crap_test, e.g. internal/crap/join_collision_test.go from PR #474) breaks the cycle and exercises the full public entry point (crap.Analyze with DefaultOptions plus injected mocks) rather than internals — the first real consumer of the mocks, validating their stated purpose. External-package helpers (e.g. floatClose) cannot collide with internal-package test helpers, but also cannot be shared with them.
