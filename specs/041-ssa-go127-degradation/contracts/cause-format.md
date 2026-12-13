# Contract: Degradation Cause Format

**Feature**: `041-ssa-go127-degradation`
**Applies to**: every diagnostic channel that reports SSA
degradation (FR-005)

---

## Cause string

A cause is the sanitized rendering of the underlying load
or build error that triggered degradation. It is produced
by `sanitizeCause(cause string, moduleDir string) string`
in `internal/provider/goprovider/contract.go`.

### Rules (FR-006)

1. **One line** — only the first line of the raw error
   (split on `\n`, take `[0]`) is kept. Stack traces and
   multi-line messages are truncated.
2. **Trimmed** — leading and trailing whitespace removed.
3. **Relativized** — absolute paths that fall under
   `moduleDir` are replaced with the module-relative form
   (the same convention as `pathglob.Rel` elsewhere). No
   other PII or secret redaction beyond this.
4. **Capped** — at most 200 Unicode runes. When truncated,
   the string ends with `…` (U+2026) and the total length
   is 200 runes including the marker.
5. **Non-empty** — if the raw error is empty or whitespace-
   only, the cause is `"unknown"` or the raw error's
   `Error()` as-is (at least one rune).

### Stderr warning

```
warning: SSA degraded for <package>: <cause>, contract coverage unavailable
```

The previous form without a cause:

```
warning: SSA degraded for <package>, contract coverage unavailable
```

is no longer emitted. The `<cause>` is the sanitized
string above, always present.

The `quality.Assess` warning at `internal/quality/
quality.go:132` keeps its existing text but gains the same
sanitization:

```
warning: SSA construction failed for <pkg>, quality results are partial: <cause>
```

### Example

```
warning: SSA degraded for github.com/example/proj/internal/foo: cannot parse file internal/foo/bar.go: unexpected token, contract coverage unavailable
```

---

## Backward compatibility

Existing consumers that match on `SSA degraded for` keep
matching. Consumers that parse the warning exactly must
tolerate the `": <cause>"` suffix. The structured JSON
path (`ssa_degraded_details`) is the stable machine-readable
form; the warning is human-readable.
