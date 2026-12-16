---
tag: test-quality
author: jay-flowers
category: gotcha
created_at: 2026-12-16T20:55:54Z
identity: test-quality-20261216T205554-jay-flowers
tier: draft
as_of: "gaze@732223b8df104eb507c051069ad4e2a43d1ec213"
---

In internal/scaffold, the CI-template golden files guard template↔fixture byte-identity, not semantic correctness: a structural error (e.g., a YAML key at the wrong indentation) introduced into the template propagates into the regenerated golden, and presence-only substring checks stay green — the suite's own failure message instructs regenerating the golden from the template, so the fixture tracks the defect. When adding a semantic input to a scaffolded workflow template (like the check-latest flag in the setup-go with-block), assert it structurally: fetch the step via the workflowStep helper and check its with-map, the way TestRenderCIWorkflowTemplate_VariantYAMLStructure does for the Node/Python/Bun setup steps. Presence-only raw checks verify text, not placement.
