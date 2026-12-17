---
tag: ci-cd
author: jay-flowers
category: pattern
created_at: 2026-12-17T15:38:50Z
identity: ci-cd-20261217T153850-jay-flowers
tier: draft
as_of: "gaze@ae236f07b26256d5a12d6b74d941495c9d45db03"
---

A self-grepping guard workflow avoids matching its own file by assembling the forbidden pattern from adjacent shell-quoted segments (pattern='gh[-_ ]?h''ud' concatenates to gh[-_ ]?hud in bash), so the literal never appears in the tracked file while the assembled ERE still matches every case/separator variant under grep -i -E. PR title/body reach the script through env-context interpolation (env: PR_BODY: ${{ github.event.pull_request.body }}) read back as quoted shell variables ("${PR_BODY:-}") — the injection-safe alternative to interpolating event fields directly into run: — and git grep -n -I -i -E over the checkout covers all tracked files, including generated and mirrored assets. The guard passing on its own introducing PR doubles as proof the scrub was complete.
