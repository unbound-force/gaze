---
tag: pr-gate
author: jay-flowers
category: gotcha
created_at: 2026-12-28T02:15:34Z
identity: pr-gate-20261228T021534-jay-flowers
tier: draft
as_of: "gaze@76c52b726add65ba02a691253df07a29148a96b5"
---

A PR gate that scores a pull request against `github.event.pull_request.base.sha` compares against the base branch's tip at event time, not the merge base — so a PR that has fallen behind main inherits main's post-fork changes: functions main fixed read as PR regressions, functions main deleted read as phantom new functions, and two-dot `git diff base..HEAD` package selection pulls in packages only main touched. The failure is fail-closed and self-heals when the PR merges main, but the step summary names functions the PR never touched. Either score at `git merge-base` (the caller's base coverage must then be built at the same commit) or document the stale-base window in the gate's Limits/troubleshooting. Test fixtures that build head as a direct child of base never exercise the window — stale-base coverage needs a three-commit fixture (fork point, advanced base, PR head).
