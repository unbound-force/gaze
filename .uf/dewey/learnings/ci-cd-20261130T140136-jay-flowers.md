---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-11-30T14:01:36Z
identity: ci-cd-20261130T140136-jay-flowers
tier: draft
as_of: "gaze@1be42fb338a6b59d46df33458691e7a7bbaec069"
---

When bumping a reusable workflow's tool-version default (e.g. `gaze-version` v2.6.0→v2.7.0), audit not only every `uses:` pin and `default:` value but also any version-availability prose in the same guide ('input X ships in vN and later'). A default bump is often paired with a claim about which tag first shipped an input, and that claim is a fact about the immutable tag's contents — inputs added to main after the tag make a 'vN and later' claim plausible-but-wrong for the tagged release. The exact same sweep obligation applies: grep the document for every older pin AND every version-qualified availability statement, and reconcile both against the tag being cut. Verified on gaze PR #443, where the analyzer-inputs sentence moved from 'v2.6.0 and later' to 'v2.7.0 and later' because #422 merged after the v2.6.0 tag.
