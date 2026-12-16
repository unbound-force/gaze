---
topic: external-analyzer-protocol
tier: draft
compiled_at: 2026-12-14T07:34:39Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - external-analyzer-protocol-20260901T213112-jay-flowers
  - external-analyzer-protocol-20260901T213116-jay-flowers
  - external-analyzer-protocol-20260902T191435-jay-flowers
---

# external-analyzer-protocol

## Adding a JSON-RPC method

For a new method in `ExternalSideEffectAnalyzer`, follow the file-per-concern pattern in `internal/adapter/`: `classify_signals`, for example, lives in `classify.go`. [external-analyzer-protocol-20260901T213112-jay-flowers]

Separate the I/O from the merge: have the fetch function warn on stderr and return `nil` for transport, protocol, or unmarshalling failures, and keep the merge function a pure data transformation that can be tested without I/O. [external-analyzer-protocol-20260901T213112-jay-flowers] When the caller handles every failure by continuing without the data, prefer a single return value over returning an error the caller will not use; this follows design decision D3 on graceful degradation. [external-analyzer-protocol-20260901T213112-jay-flowers] Wire classification into both `loadBatch()` and `loadStreaming()` with a single `classifyAndMerge()` call in each flow. [external-analyzer-protocol-20260901T213112-jay-flowers]

## Capability gating and integration tests

Use the `Session` struct’s `Providers` field as the integration point for capability gating: add a field such as `SideEffects` to `adapter.Providers` and populate it only when the analyzer advertises the corresponding capability, such as `classify_signals: true`. [external-analyzer-protocol-20260901T213116-jay-flowers] Pass the configuration from `NewSession` to `NewExternalSideEffectAnalyzer` so the adapter can use the configured classification thresholds. [external-analyzer-protocol-20260901T213116-jay-flowers]

Update `internal/protocol/testdata/fake_analyzer/main.go` to advertise the new capability and return realistic data for integration tests. [external-analyzer-protocol-20260901T213116-jay-flowers] When removing a CLI guard, such as the one that blocked `--analyzer` on `gaze quality`, replace the rejection test with an acceptance test and cover the binary-not-found error path. [external-analyzer-protocol-20260901T213116-jay-flowers]

## Accessing provider-specific metadata

Keep `crap.ContractCoverageProvider` narrow for the shared scoring engine; provider-specific metadata such as detection confidence belongs on the concrete provider. [external-analyzer-protocol-20260902T191435-jay-flowers] Explicitly specify the comma-ok assertion `ecp, ok := providers.ContractCoverage.(*adapter.ExternalContractCoverageProvider)` rather than a bare assertion. [external-analyzer-protocol-20260902T191435-jay-flowers] Read the metadata only when the assertion succeeds, and retain zero-value defaults when it fails, as it can with mock providers in tests. [external-analyzer-protocol-20260902T191435-jay-flowers]
