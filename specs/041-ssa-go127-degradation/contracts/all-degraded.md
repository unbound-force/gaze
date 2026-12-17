# Contract: All-Degraded Header Flag

**Feature**: `041-ssa-go127-degradation`
**Applies to**: every report surface when every analyzable
package is SSA-degraded (FR-008/009/010)

---

## Condition

```
allDegraded = len(SSADegradedPackages) > 0
           && len(SSADegradedPackages) == totalPackagesAttempted
```

`totalPackagesAttempted` is the number of packages Gaze
tried to analyze in the run (not the number of packages in
the module — excluded or empty packages are not counted).

The flag MUST NOT appear when:

- Only a subset of packages degraded.
- No packages degraded.
- SSA diagnostics are absent (external analyzer path,
  or no degradation at all — FR-010).

---

## Text report (`gaze crap --format=text`)

A header-level block **before** `--- Summary ---`, using the
existing style system:

```
  ⚠ SSA analysis degraded in all packages — contract
    coverage and GazeCRAP are unavailable due to a
    tooling limitation, not a coverage gap.
```

Followed by the per-package list (now with causes):

```
  ⚠ SSA construction failed for 2 package(s):
    - github.com/example/proj/internal/foo: cannot parse file internal/foo/bar.go: ...
    - github.com/example/proj/internal/baz: SSA build failed: type error in baz.go:12
  Contract coverage and GazeCRAP metrics are partial.
```

When all-degraded, both blocks appear — the header notice
is distinct from the per-package list. The wording
identifies the condition as a **tooling limitation, not a
coverage gap**.

## Markdown report (`gaze report --format=markdown`)

A `> ⚠️` callout at the top of the document, before the
first section:

```markdown
> ⚠️ SSA analysis degraded in all packages — contract coverage and GazeCRAP are unavailable due to a tooling limitation, not a coverage gap.
```

The existing `writeSSACallout` per-package list follows in
its current location, now with causes (see `cause-format.md`).

## HTML report

An equivalent banner in `internal/crap/crap.html.tmpl`
rendered when `ssa_all_degraded` is true.

## JSON

```json
"ssa_all_degraded": true
```

Machine-readable flag so CI automation can branch on it
(FR-009). Absent when `false`.

---

## Negative cases

| Scenario | Header notice | JSON flag | Per-package list |
|----------|--------------|-----------|------------------|
| All packages degraded | YES | `true` | YES (with causes) |
| Some packages degraded | NO | absent | YES (with causes) |
| No packages degraded | NO | absent | absent |
| External analyzer path | NO | absent | absent |

---

## Wording

The header notice MUST state:

- SSA is degraded in all packages.
- Contract coverage and GazeCRAP are unavailable.
- The reason is a **tooling limitation, not a coverage gap**.

The exact phrasing above is the contract; variations that
omit any of the three points violate FR-008.
