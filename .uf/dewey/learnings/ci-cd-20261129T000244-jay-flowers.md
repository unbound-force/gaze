---
tag: ci-cd
author: jay-flowers
category: gotcha
created_at: 2026-11-29T00:02:44Z
identity: ci-cd-20261129T000244-jay-flowers
tier: draft
as_of: "gaze@4e2e1998d7e0ef9c16b90e365a28f49b75617125"
---

A Dependabot minor-version bump of a SHA-pinned reusable *release* workflow (workflow_dispatch-only) changes the effective callee contract with no CI exercise. The caller's guard tests can pin the pin's shape (full 40-hex SHA + semver comment) and the exact `with:`/`secrets` set the repo passes, but they cannot assert the new tag still *declares* every passed input or kept its defaults (`allow_prerelease`, install checks, cask/tap behavior). A callee input rename or default change therefore stays latent until the next real release. On such a bump, verify the new tag's `on.workflow_call.inputs` block against the caller's `with:`/`secrets` keys (or record an explicit acceptance of the risk) — the callee being SHA-pinned makes the content auditable but not the change. Distinct from the migration case (dropped inputs in a rewrite): here nothing in the caller changed, so diffing the caller is not enough.
