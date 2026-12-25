---
tag: uf-unleash
author: jay-flowers
category: gotcha
created_at: 2026-12-25T22:03:40Z
identity: uf-unleash-20261225T220340-jay-flowers
tier: draft
as_of: "gaze@5e8a7d421467cc73bd1a06b1e044e8260dfea74c"
evidence:
  - ".uf/progress/opsx-analysis-root-config-from-invocation-dir/human-decisions.json"
---

In /uf.unleash OpenSpec runs, when the spec-review gate consolidates to APPROVE WITH ADVISORIES (persisted canonical decision ESCALATED), the advancement checkpoints implement and implement-phase-N reject with escalated_advisory_unrelayed (SYNTH-004) until the checkpoint call itself carries human_decision_ref naming a decision_id recorded after that iteration. Recording the human decision via record_human_decision (or relaying it through uf_delegate_command's human_decisions parameter, which stamps its own decision_id for the child session) is necessary but not sufficient: the orchestrator's own implement-phase-N checkpoint calls must cite the decision_id explicitly in the human_decision_ref parameter. Citing the question-tool decision recorded right after the escalation discharged the hold on all six phase checkpoints in one pass.
