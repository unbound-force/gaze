---
topic: adapter-call-unmarshal-helper
tier: draft
compiled_at: 2026-12-14T07:31:35Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - adapter-call-unmarshal-helper-20260827T151141-yvonne-devlin
  - adapter-call-unmarshal-helper-20260827T151149-yvonne-devlin
  - adapter-call-unmarshal-helper-20260827T151158-yvonne-devlin
---

# adapter-call-unmarshal-helper

## Helper scope and error compatibility

`callAndUnmarshal[T]` distinguishes three failure paths: call failures (`"%s protocol call"`), protocol errors (`"%s protocol error"`), and result decoding failures (`"parsing %s result"`). [adapter-call-unmarshal-helper-20260827T151158-yvonne-devlin]

The three batch sites—`complexity`, `coverage`, and `analyze`—migrated cleanly because their method constants already matched the human-facing prefixes, so the templates reproduced the legacy messages exactly. [adapter-call-unmarshal-helper-20260827T151158-yvonne-devlin]

In `session.go`, `Initialize` used three distinct messages: `"initialize handshake"`, `"initialize error"`, and `"parsing initialize result"`. [adapter-call-unmarshal-helper-20260827T151158-yvonne-devlin] The helper’s uniform templates could not preserve all three without fragile prefix translation, so design D2 kept the original inline error handling and per-branch `s.client.Close()` cleanup, bringing adoption to three sites instead of the planned four. [adapter-call-unmarshal-helper-20260827T151158-yvonne-devlin]

Before extracting a shared error helper, audit the exact message at each call site and leave exceptions inline when necessary: preserving operator-facing strings used by log searches and alert rules matters more than maximizing adoption. [adapter-call-unmarshal-helper-20260827T151158-yvonne-devlin]

## Testing result decoding failures

The fake analyzer’s `--malformed-json` flag corrupts the JSON-RPC envelope, so `protocol.Client.Call` fails before the helper decodes the result and the failure surfaces as a transport error (`"<method> protocol call: %w"`). [adapter-call-unmarshal-helper-20260827T151141-yvonne-devlin]

To exercise `json.Unmarshal(resp.Result, &result)` inside the helper, keep the envelope valid and decode its well-formed result into a test-only type such as `type mismatchedResult struct{ Functions string `json:"functions"` }`, which expects a string where the result contains an array. [adapter-call-unmarshal-helper-20260827T151141-yvonne-devlin] Assert that the error contains `"parsing <method> result"` and that `errors.Unwrap` returns a non-nil error, confirming that `%w` preserved the underlying error. [adapter-call-unmarshal-helper-20260827T151141-yvonne-devlin]

## Sharing the fake analyzer across subtests

In `internal/adapter/`, the existing `TestMain` in `package adapter_test` builds and caches the fake analyzer binary. [adapter-call-unmarshal-helper-20260827T151149-yvonne-devlin] Tests in `package adapter` can access the unexported `callAndUnmarshal`, but they compile into the same test binary and therefore cannot declare a second `TestMain` or access the external package’s unexported `fakeBinaryPath`. [adapter-call-unmarshal-helper-20260827T151149-yvonne-devlin]

Build a separate copy lazily for the internal tests using package-level `binaryPath string`, `buildOnce sync.Once`, and `buildErr error`. [adapter-call-unmarshal-helper-20260827T151149-yvonne-devlin] Do not register temp-directory removal with `t.Cleanup` inside `Once.Do`: it captures the first calling subtest’s `*testing.T`, so cleanup removes the shared binary when that subtest ends and a later subtest can fail with `"analyzer binary ... not found"`. [adapter-call-unmarshal-helper-20260827T151149-yvonne-devlin] This setup leaves roughly 4–5 MB in the OS temp directory because there is no package-level teardown hook without a `TestMain`. [adapter-call-unmarshal-helper-20260827T151149-yvonne-devlin]
