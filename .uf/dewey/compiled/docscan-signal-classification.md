---
topic: docscan-signal-classification
tier: draft
compiled_at: 2026-12-14T07:33:49Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - docscan-signal-classification-20260929T131920-jay-flowers
  - docscan-signal-classification-20260929T131920-jay-flowers-2
  - docscan-signal-classification-20260929T131926-jay-flowers
---

# docscan-signal-classification

## Carrying the classification key

`taxonomy.Signal` has only `Source`, `Weight`, `SourceFile`, `Excerpt`, and `Reasoning` fields, so it cannot carry the `(package, function, side_effect_type)` key that the merge step needs to group documentation-derived signals. [docscan-signal-classification-20260929T131920-jay-flowers]

Define a carrier in the deriving package, such as `docsignal.DerivedSignal`, with `Package`, `Function`, and `SideEffectType` fields and an embedded `taxonomy.Signal`. [docscan-signal-classification-20260929T131920-jay-flowers] This gives the merge step its grouping key without changing `taxonomy.Signal` or reusing `protocol.ClassifySignalData`. [docscan-signal-classification-20260929T131920-jay-flowers] This was a critical spec-review finding that blocked implementation of #285 until the key had a dedicated carrier. [docscan-signal-classification-20260929T131920-jay-flowers]

## Assigning source weights

Classify documentation by filename, not by proximity tier: files named `README*` map to `readme` (±15) regardless of priority, and all other docs map to `architecture_doc` (±25). [docscan-signal-classification-20260929T131926-jay-flowers] Sidecar overrides use ±30. [docscan-signal-classification-20260929T131926-jay-flowers]

The original priority-based rule grouped `PrioritySamePackage` and `PriorityModuleRoot` separately from `PriorityOther`, assigning two different weights to the same document class in contradictory acceptance scenarios. [docscan-signal-classification-20260929T131926-jay-flowers] The filename-based rule makes the weighting deterministic and brings every acceptance scenario into agreement with the weight table. [docscan-signal-classification-20260929T131926-jay-flowers]

## Linting in Gaze

When the local Go toolchain is newer than the `golangci-lint` binary's build version, the full-repository lint run can panic with `file requires newer Go version go1.26 (application built with go1.25)`. [docscan-signal-classification-20260929T131920-jay-flowers-2] Treat this as a pre-existing toolchain mismatch, not a branch regression. [docscan-signal-classification-20260929T131920-jay-flowers-2] Scope linting to specific packages instead of `./...`; for example, `golangci-lint run ./internal/adapter/... ./internal/protocol/...` reported zero issues. [docscan-signal-classification-20260929T131920-jay-flowers-2]
