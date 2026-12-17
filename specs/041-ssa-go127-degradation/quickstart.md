# Quickstart: SSA Go 1.27 Degradation Fix

**Feature**: `041-ssa-go127-degradation`
**Branch**: `041-ssa-go127-degradation`

---

## Prerequisites

- Go 1.27.x toolchain installed (or the closest available
  patch — `actions/setup-go` resolves `1.27` to the latest
  `1.27.x`).
- This branch checked out and built: `go build ./...` passes.

---

## 1. Verify the toolchain bump

```bash
go list -m golang.org/x/tools
# expect v0.54.0 (or newer v0.54.x)

grep '^go ' go.mod
# expect go 1.27.5 (or go 1.27)

grep 'go-version' .github/workflows/test.yml
# expect ["1.24", "1.25", "1.27"] in both matrices
```

---

## 2. Verify Go 1.27 SSA no longer degrades

Use a Go 1.27 fixture (a minimal module with
`go 1.27.5` and at least one function that previously
triggered degradation — the plan's Phase 0 fixture or the
downstream consumer reproduction).

```bash
# From the fixture directory (go 1.27.5 module):
go test -race -count=1 -coverprofile=coverage.out ./...

# From the gaze repo (built from this branch):
go build -o /tmp/gaze ./cmd/gaze

/tmp/gaze report ./... \
  --format=json \
  --coverprofile=/path/to/fixture/coverage.out \
  > /tmp/report.json

# No degraded packages (or only genuine build errors):
jq '.summary.ssa_degraded_packages // [] | length' /tmp/report.json
# expect 0

jq '.summary.ssa_degraded_details // []' /tmp/report.json
# expect [] (no degraded entries)

# Contract coverage populated:
jq '.summary.avgContractCoverage // .summary.avg_contract_coverage' /tmp/report.json
# expect non-null, > 0 for tested packages
```

Second check via `gaze crap`:

```bash
/tmp/gaze crap ./... \
  --coverprofile=/path/to/fixture/coverage.out \
  --format=json \
  > /tmp/crap.json

jq '.summary.ssa_degraded_packages // [] | length' /tmp/crap.json
# expect 0

jq '.summary.quadrant_counts' /tmp/crap.json
# expect non-zero distribution (not all zero)

jq '.summary.ssa_all_degraded // false' /tmp/crap.json
# expect false
```

---

## 3. Verify degradation warnings carry causes

Synthesize a degraded package (for example a fixture with a
deliberate SSA-unfriendly file, or inject a failing
`BuildSSAFunc` via a test binary):

```bash
/tmp/gaze report ./... --format=text 2> /tmp/stderr.txt > /tmp/text.txt

# Stderr warning names package AND cause:
grep 'SSA degraded for' /tmp/stderr.txt
# expect: warning: SSA degraded for <pkg>: <cause>, contract coverage unavailable

# Text report lists degraded packages with causes:
grep -A5 'SSA' /tmp/text.txt
# expect package name and cause on the same entry

# JSON carries per-package causes:
jq '.summary.ssa_degraded_details' /tmp/report.json
# expect [{package, cause}, ...] with non-empty cause strings

# Backward compat: old field still present:
jq '.summary.ssa_degraded_packages' /tmp/report.json
# expect ["<pkg>", ...] same packages as details
```

Cause sanitization (one line, ≤ 200 chars, module-relative
paths):

```bash
jq -r '.summary.ssa_degraded_details[].cause' /tmp/report.json | while read line; do
  # No newlines inside cause (one line)
  # Length check:
  echo "$line" | wc -m  # expect ≤ 200
  # No absolute host paths beyond module-relative form
  echo "$line" | grep -q '^/' && echo "FAIL: absolute path" || echo "ok"
done
```

---

## 4. Verify all-degraded header flag

On a fixture (or synthetic payload) where every analyzable
package is degraded:

```bash
# Text report — prominent header before summary:
grep -n 'SSA.*all packages' /tmp/text.txt
# expect match in header area, before "--- Summary ---"

# Markdown report:
grep -n 'SSA.*all packages' /tmp/report.md
# expect callout near top, e.g. > ⚠️ SSA analysis degraded in all packages

# JSON — machine-readable flag:
jq '.summary.ssa_all_degraded' /tmp/report.json
# expect true

# Negative: partial degradation must NOT set the flag:
# (run against a fixture with one healthy + one degraded package)
jq '.summary.ssa_all_degraded // false' /tmp/partial.json
# expect false (or absent)

# Negative: external analyzer path must NOT emit SSA diagnostics:
# (run with --analyzer pointing at a fixture — no SSA section)
```

---

## 5. Verify no regression on Go 1.24 / 1.25

```bash
# Using the gaze repo's own packages (go 1.27 directive but
# exercises older language features too):
/tmp/gaze report ./... --format=json --coverprofile=coverage.out > /tmp/self.json
jq '.summary.total_functions' /tmp/self.json  # expect > 0
jq '.summary.ssa_degraded // false' /tmp/self.json  # expect false

# CI matrix: push this branch and watch GitHub Actions —
# unit-and-integration and e2e must pass on 1.24, 1.25, 1.27.
```

---

## 6. Investigate the coverage anomaly

```bash
# Ground truth from go test:
go test -coverprofile=coverage.out ./internal/dispatcher/ # or the relevant pkg
go tool cover -func=coverage.out | grep Sessions
# note the function's true coverage %

# Gaze's join:
go build -o /tmp/gaze ./cmd/gaze
/tmp/gaze crap --coverprofile=coverage.out ./internal/dispatcher/... --format=json \
  | jq '.scores[] | select(.function | contains("Sessions")) | .line_coverage'
# compare — if still 0% when ground truth is non-zero, a
# distinct join bug exists and FR-012 applies
```

---

## 7. CI verification

```bash
# Local CI parity (same commands as .github/workflows/test.yml):
go test -race -count=1 -short ./...
go test -race -count=1 -run TestRunSelfCheck -timeout 30m ./cmd/gaze/...

# Lint:
golangci-lint run
```

Push and confirm the `CI OK` check passes with the
three-entry matrix.
