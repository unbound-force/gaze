---
topic: add-analyze-html-output
tier: draft
compiled_at: 2026-12-14T07:31:53Z
compiled_by: dewey-distill-auto
synthesis_model: gpt-6.2-sol
sources:
  - add-analyze-html-output-20260915T152109-yvonne-devlin
  - add-analyze-html-output-20260915T152109-yvonne-devlin-2
  - add-analyze-html-output-20260915T152117-yvonne-devlin
---

# add-analyze-html-output

## HTML rendering and escaping

Use Go’s `html/template` with an embedded, self-contained template and ordinary string fields in the view model to produce safe, deterministic HTML reports. [add-analyze-html-output-20260915T152109-yvonne-devlin]

JSON-marshal opaque `SideEffect.Detail` maps before rendering so string keys are sorted deterministically and the template can apply contextual HTML escaping to the resulting string. [add-analyze-html-output-20260915T152109-yvonne-devlin] If a detail value cannot be marshaled, fail before template execution rather than silently omitting it. [add-analyze-html-output-20260915T152109-yvonne-devlin] Adversarial tests should assert the exact escaped detail representation and reject any unescaped fallback. [add-analyze-html-output-20260915T152109-yvonne-devlin]

## Command-scoped format validation

Let `cliutil.ValidateFormat` accept optional extra formats, and have only `runAnalyze` pass `"html"`. [add-analyze-html-output-20260915T152109-yvonne-devlin-2] Unchanged commands pass no extras and retain their legacy text/JSON allowlist, so they reject HTML rather than silently falling back to text. [add-analyze-html-output-20260915T152109-yvonne-devlin-2] Build invalid-format guidance from the formats available to the caller so it includes any opted-in formats while remaining byte-for-byte identical for unchanged callers. [add-analyze-html-output-20260915T152109-yvonne-devlin-2]

## Pre-merge website tracking

User-facing CLI changes require a separate tracking issue in `unbound-force/website` before merge. [add-analyze-html-output-20260915T152117-yvonne-devlin] Workspace policy prohibits agents from creating GitHub issues, so save a complete draft in `website-issue.md` and mark it **NOT YET CREATED**. [add-analyze-html-output-20260915T152117-yvonne-devlin] The draft supports handoff but does not satisfy the pre-merge requirement: a human must create the issue before merging. [add-analyze-html-output-20260915T152117-yvonne-devlin]
