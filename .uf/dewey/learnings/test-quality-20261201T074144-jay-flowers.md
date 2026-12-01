---
tag: test-quality
author: jay-flowers
category: pattern
created_at: 2026-12-01T07:41:44Z
identity: test-quality-20261201T074144-jay-flowers
tier: draft
as_of: "gaze@7f39ed8b549cfbe0490ccbaa33afeae14dcfd787"
---

String pins on generated output verify only self-consistency: when a template regresses and its test pins are written from the same wrong assumption, pin and template are wrong together and every pin passes. In gaze issue #446, every existing pin (stageRun, uploadPath, golden file) passed on a Node CI template whose upload matched no files. The fix pattern: for generated shell/YAML contracts, add an executed-contract guard that renders the template, extracts the command and its consumer's expectation from the rendered output (the staging step's run command and the upload step's path), and executes one against the other — resolve the workflow expression against a t.TempDir(), export the matching env var via t.Setenv, run the command via sh -c in a synthetic workspace, and assert the artifact lands exactly where the consumer looks. When two spellings of one location exist in two languages (shell env var vs workflow expression), only executing one against the other catches drift. Add an absolute-path guard (filepath.IsAbs on the resolved path) so a template that drops the expression fails immediately.
