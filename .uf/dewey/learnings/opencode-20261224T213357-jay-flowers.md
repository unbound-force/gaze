---
tag: opencode
author: jay-flowers
category: gotcha
created_at: 2026-12-24T21:33:57Z
identity: opencode-20261224T213357-jay-flowers
tier: draft
as_of: "gaze@74fc3f19ad380175a8f9a3735f0679550c099658"
---

In a parented child opencode session (subagent depth 1), the Task tool cannot dispatch nested subagents — it fails with "Subagent depth limit reached (1)". Fallbacks: run the prescribed agent command directly and record the deviation (worked for review-council Phase 1b Gaze: ran the gaze-reporter agent's gaze report command and passed the output), or use uf_delegate_command for content work. Never plan on Task-tool fan-out from a child session.
