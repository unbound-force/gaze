---
tag: analysis-root
author: jay-flowers
category: pattern
created_at: 2026-12-25T22:03:42Z
identity: analysis-root-20261225T220342-jay-flowers
tier: draft
as_of: "gaze@5e8a7d421467cc73bd1a06b1e044e8260dfea74c"
evidence:
  - "dewey:cmd/gaze/main.go"
  - "dewey:internal/aireport/runner.go"
  - "dewey:internal/provider/goprovider/contract.go"
  - "dewey:openspec/changes/analysis-root-config-from-invocation-dir/specs/analysis-root/spec.md"
---

Analysis-tool trust boundary (gaze issue #554): when a tool accepts --analysis-root pointing at untrusted content (e.g. a PR head), governance inputs — .gaze.yaml in full (thresholds, excludes, baseline path) and the default .gaze/baseline.json — must be discovered from the invocation directory (the trusted checkout the tool runs from), never from the analysis root; only analyzed inputs (source packages, coverage profiles) resolve from the analysis root. Otherwise the analyzed party can loosen its own gate: exclude its own packages, relax thresholds, or swap its own baseline. Explicit --config/--baseline/--baseline-root flags keep their explicit-path semantics on top of this. Implemented via invocationConfigDir/invocationConfigDirWith walk-up discovery in cmd/gaze/main.go, threaded through runCrap and runQuality (including external-analyzer initExternalSession), and RunnerOptions.ConfigDir into GoContractCoverageProvider.ConfigDir for the report path; config/baseline load failures behave exactly as the flag-omitted path does.
