# Contract: Degraded JSON Fields

**Feature**: `041-ssa-go127-degradation`
**Applies to**: CRAP report JSON (`internal/crap`), quality
report JSON (`internal/taxonomy` + `internal/report`), and
the `gaze report` payload (`internal/aireport`)

---

## New fields — additive, omitempty

### SSADegradedDetails

```json
"ssa_degraded_details": [
  { "package": "github.com/example/proj/internal/foo", "cause": "cannot parse file internal/foo/bar.go: unexpected token" },
  { "package": "github.com/example/proj/internal/baz", "cause": "SSA build failed: type error in baz.go:12" }
]
```

Schema:

```json
"SSADegradedPackage": {
  "type": "object",
  "required": ["package", "cause"],
  "properties": {
    "package": { "type": "string" },
    "cause":   { "type": "string" }
  }
}
```

Container field:

```json
"ssa_degraded_details": {
  "type": "array",
  "items": { "$ref": "#/$defs/SSADegradedPackage" }
}
```

Present only when at least one package degraded. When
present, its length equals `ssa_degraded_packages` length
and entries are index-aligned (same package at `i`).

### SSAAllDegraded

```json
"ssa_all_degraded": true
```

Schema:

```json
"ssa_all_degraded": { "type": "boolean" }
```

Present only when `true` (see `all-degraded.md`). Absent
(`omitempty`) otherwise. In `crap.Summary` it is `*bool`
so `nil` means absent; in `taxonomy.PackageSummary` and
the report payload it is `bool` with `omitempty` (absent
when `false`).

---

## Existing fields — unchanged

```json
"ssa_degraded": true,
"ssa_degraded_packages": ["github.com/example/proj/internal/foo"]
```

These retain their meaning (FR-007). `ssa_degraded_packages`
is still the canonical list of degraded import paths.
Consumers that only read it keep working. New code populates
both fields together; `ssa_degraded_details` is the richer
form.

---

## Healthy runs — byte-identical

When no package degraded, neither new field is present in
the JSON. A healthy run's JSON is byte-identical to before
(except for indirect effects of the toolchain bump on
coverage numbers).

---

## Schema validation

`internal/report/schema.go` is updated with the new
definitions. The existing schema validation test is extended
to accept the new fields and to assert:

- A payload with `ssa_degraded_details` passes.
- A payload with `ssa_all_degraded: true` passes.
- A payload with only the old `ssa_degraded_packages`
  still passes.
- A healthy payload with neither new field still passes.
