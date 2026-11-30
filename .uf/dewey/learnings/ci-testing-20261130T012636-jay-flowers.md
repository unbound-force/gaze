---
tag: ci-testing
author: jay-flowers
category: gotcha
created_at: 2026-11-30T01:26:36Z
identity: ci-testing-20261130T012636-jay-flowers
tier: draft
as_of: "gaze@66994e8e4c301e28d65cdaa0f9eca36bcaf9cf48"
---

When a change deletes or renames a CI secret, the negative-space regression guard must sweep every live file that consumed the secret, not only the workflow. In gaze PR #436, the forbidden-substring list gained HOMEBREW_TAP_GITHUB_TOKEN but scanned only .github/workflows/release.yml, while .goreleaser.yaml's removed `token: "{{ .Env.HOMEBREW_TAP_GITHUB_TOKEN }}"` line had zero test coverage — no test reads .goreleaser.yaml, PR CI never runs GoReleaser (release is manual workflow_dispatch via ship), and yamllint checks syntax only. The deleted secret's name could be reintroduced in the goreleaser config with every check green, surfacing only at release time. Grep the whole repo for the old secret name, distinguish live files from immutable historical specs/archived task records, and extend the forbidden-substring assertion to each live consumer.
