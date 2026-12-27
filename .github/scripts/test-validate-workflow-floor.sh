#!/usr/bin/env bash
#
# Tests for validate-workflow-floor.sh.
#
# Two layers:
#   1. Repository-state invariants — this repository itself must stay
#      governed by the floor validation. The expected floor set —
#      minWorkflowTag, minAnalyzerWorkflowTag, and minGateWorkflowTag, each
#      declared exactly once, canonical, and pinned to v2.3.0 / v2.7.0 /
#      v2.11.0 — the reusable workflow's analyzer inputs, and the reusable
#      gate workflow are asserted directly, so a floor
#      constant added, removed, renamed, or relocated (or the workflow
#      losing its analyzer inputs) fails here instead of letting the
#      validator silently skip releases.
#   2. Synthetic-repo cases — each case builds a throwaway git repo with a
#      controlled scaffold.go, workflow file, and tag layout, then asserts
#      the validator's exit status.

set -euo pipefail
export LC_ALL=C

repository_root="$(git rev-parse --show-toplevel)"
validator="$repository_root/.github/scripts/validate-workflow-floor.sh"
temporary_directory="$(mktemp -d)"
trap 'rm -rf "$temporary_directory"' EXIT

workflow_file=".github/workflows/reusable_gaze_ai_report.yml"
analyzer_input_pattern='^[[:space:]]*analyzer:'

# --- Repository-state invariants -------------------------------------------
#
# Pin the exact floor set this repository must carry: the Go-variant floor
# (minWorkflowTag) and the analyzer floor for the Node/Python variants
# (minAnalyzerWorkflowTag). Discovery mirrors the validator's shape-based
# min...Tag grammar, so a floor renamed outside the convention, relocated
# out of scaffold.go, joined by a third declaration, or repinned fails here
# until the expectations — and the validator's coverage of them — are
# consciously reviewed.

expected_go_floor="v2.3.0"
expected_analyzer_floor="v2.7.0"
expected_gate_floor="v2.11.0"
expected_floor_count=3
gate_workflow_file=".github/workflows/reusable_gaze_gate.yml"
floor_pattern='^[[:space:]]*const (min[A-Za-z]*Tag) = "([^"]*)"'

# floor_declaration_count <name> prints how many discovered declarations
# carry <name>.
floor_declaration_count() {
  local name="$1" i count=0
  for (( i=0; i<${#floor_names[@]}; i++ )); do
    if [[ "${floor_names[i]}" == "$name" ]]; then
      count=$((count + 1))
    fi
  done
  printf '%s\n' "$count"
}

# floor_value <name> prints the value of <name>'s single declaration.
floor_value() {
  local name="$1" i
  for (( i=0; i<${#floor_names[@]}; i++ )); do
    if [[ "${floor_names[i]}" == "$name" ]]; then
      printf '%s\n' "${floor_values[i]}"
      return 0
    fi
  done
  return 1
}

if [[ ! -f "$repository_root/internal/scaffold/scaffold.go" ]]; then
  printf 'internal/scaffold/scaffold.go is missing; the workflow-floor constants have moved\n' >&2
  exit 1
fi

floor_names=()
floor_values=()
while IFS= read -r floor_line || [[ -n "$floor_line" ]]; do
  if [[ "$floor_line" =~ $floor_pattern ]]; then
    floor_names+=("${BASH_REMATCH[1]}")
    floor_values+=("${BASH_REMATCH[2]}")
  fi
done <"$repository_root/internal/scaffold/scaffold.go"

if [[ ${#floor_names[@]} -ne "$expected_floor_count" ]]; then
  printf 'expected exactly %d workflow-floor declarations in internal/scaffold/scaffold.go (minWorkflowTag, minAnalyzerWorkflowTag, minGateWorkflowTag); found %d\n' \
    "$expected_floor_count" "${#floor_names[@]}" >&2
  exit 1
fi

for expected_name in minWorkflowTag minAnalyzerWorkflowTag minGateWorkflowTag; do
  count="$(floor_declaration_count "$expected_name")"
  if [[ "$count" -ne 1 ]]; then
    printf 'expected exactly one %s declaration in internal/scaffold/scaffold.go, found %s\n' \
      "$expected_name" "$count" >&2
    exit 1
  fi
done

repo_go_floor="$(floor_value minWorkflowTag)"
repo_analyzer_floor="$(floor_value minAnalyzerWorkflowTag)"

canonical_tag_pattern='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
if [[ ! "$repo_go_floor" =~ $canonical_tag_pattern ]]; then
  printf 'minWorkflowTag must be a canonical release tag, found: %s\n' "$repo_go_floor" >&2
  exit 1
fi
if [[ ! "$repo_analyzer_floor" =~ $canonical_tag_pattern ]]; then
  printf 'minAnalyzerWorkflowTag must be a canonical release tag, found: %s\n' "$repo_analyzer_floor" >&2
  exit 1
fi
if [[ "$repo_go_floor" != "$expected_go_floor" ]]; then
  printf 'minWorkflowTag is pinned to %s; expected %s (the first release tag containing %s)\n' \
    "$repo_go_floor" "$expected_go_floor" "$workflow_file" >&2
  exit 1
fi
repo_gate_floor="$(floor_value minGateWorkflowTag)"
if [[ "$repo_gate_floor" != "$expected_gate_floor" ]]; then
  printf 'minGateWorkflowTag is pinned to %s; expected %s (the first release tag containing %s)\n' \
    "$repo_gate_floor" "$expected_gate_floor" "$gate_workflow_file" >&2
  exit 1
fi
if [[ ! -f "$repository_root/$gate_workflow_file" ]]; then
  printf 'repository is missing %s, which minGateWorkflowTag points at\n' "$gate_workflow_file" >&2
  exit 1
fi
if [[ "$repo_analyzer_floor" != "$expected_analyzer_floor" ]]; then
  printf 'minAnalyzerWorkflowTag is pinned to %s; expected %s (the first release tag whose workflow defines the analyzer inputs)\n' \
    "$repo_analyzer_floor" "$expected_analyzer_floor" >&2
  exit 1
fi

if [[ ! -f "$repository_root/$workflow_file" ]]; then
  printf 'repository is missing %s\n' "$workflow_file" >&2
  exit 1
fi
if ! grep -Eq "$analyzer_input_pattern" "$repository_root/$workflow_file"; then
  printf '%s does not define the analyzer inputs (analyzer: input key) that minAnalyzerWorkflowTag points at\n' \
    "$workflow_file" >&2
  exit 1
fi

# --- Synthetic-repo helpers --------------------------------------------------

repo=""

init_repo() {
  repo="$temporary_directory/$1"
  mkdir -p "$repo"
  git -C "$repo" init -q
  git -C "$repo" config user.email test@example.com
  git -C "$repo" config user.name "Gaze Test"
}

write_scaffold() {
  mkdir -p "$repo/internal/scaffold"
  if [[ -n "$1" ]]; then
    printf 'package scaffold\n\n%s\n' "$1" >"$repo/internal/scaffold/scaffold.go"
  else
    printf 'package scaffold\n' >"$repo/internal/scaffold/scaffold.go"
  fi
}

write_workflow() {
  mkdir -p "$repo/.github/workflows"
  printf 'name: Reusable Gaze AI Report\n' >"$repo/$workflow_file"
}

# write_workflow_with_analyzer_inputs writes the reusable workflow with the
# analyzer: input key defined — the workflow shape minAnalyzerWorkflowTag
# points at.
write_workflow_with_analyzer_inputs() {
  mkdir -p "$repo/.github/workflows"
  {
    printf 'name: Reusable Gaze AI Report\n'
    printf 'on:\n'
    printf '  workflow_call:\n'
    printf '    inputs:\n'
    printf '      analyzer:\n'
    printf '        description: External analyzer command\n'
    printf '        type: string\n'
    printf '        required: false\n'
  } >"$repo/$workflow_file"
}

commit_repo() {
  git -C "$repo" add -A
  git -C "$repo" commit -qm "test commit"
}

run_case() {
  local name="$1"
  local tag="$2"
  local case_repo="$3"
  local expected_status="$4"

  set +e
  "$validator" -- "$tag" "$case_repo" >/dev/null 2>&1
  actual_status=$?
  set -e

  if [[ "$actual_status" -ne "$expected_status" ]]; then
    printf '%s: expected status %s, got %s\n' \
      "$name" "$expected_status" "$actual_status" >&2
    exit 1
  fi
}

# --- Synthetic-repo cases ----------------------------------------------------

# Standard floor-bearing repo: floor v2.3.0, workflow present, floor tag
# exists at a commit that contains the workflow.
init_repo standard
write_scaffold 'const minWorkflowTag = "v2.3.0"'
write_workflow
commit_repo
git -C "$repo" tag v2.3.0
standard_repo="$repo"

run_case below-floor v2.2.9 "$standard_repo" 1
run_case at-floor v2.3.0 "$standard_repo" 0
run_case above-floor-valid v2.4.0 "$standard_repo" 0
run_case floor-prerelease v2.3.0-rc1 "$standard_repo" 1
run_case later-prerelease v2.4.0-rc1 "$standard_repo" 0
run_case malformed-tag release-2 "$standard_repo" 2
run_case malformed-prerelease-tag v2.4.0-rc..1 "$standard_repo" 2

# Above the floor, but the floor tag does not exist in the repository.
init_repo untagged-floor
write_scaffold 'const minWorkflowTag = "v2.3.0"'
write_workflow
commit_repo
run_case above-floor-missing-floor-tag v2.4.0 "$repo" 1

# Above the floor, but the floor tag points at a commit that predates the
# workflow.
init_repo floor-predates-workflow
write_scaffold 'const minWorkflowTag = "v2.3.0"'
commit_repo
git -C "$repo" tag v2.3.0
write_workflow
commit_repo
run_case above-floor-tag-predates-workflow v2.4.0 "$repo" 1

# Legacy tree predating floor governance: no constant, validator skips.
init_repo legacy
write_scaffold ''
write_workflow
commit_repo
run_case legacy-no-constant v2.4.0 "$repo" 0

# Malformed floor value in the constant.
init_repo malformed-floor
write_scaffold 'const minWorkflowTag = "banana"'
write_workflow
commit_repo
run_case malformed-floor v2.4.0 "$repo" 2

# Pre-release floor value: floors must be canonical release tags.
init_repo prerelease-floor
write_scaffold 'const minWorkflowTag = "v2.4.0-rc.1"'
write_workflow
commit_repo
run_case prerelease-floor v2.4.0 "$repo" 2

# Duplicate floor declarations.
init_repo duplicate-floor
write_scaffold 'const minWorkflowTag = "v2.3.0"
const minWorkflowTag = "v2.4.0"'
write_workflow
commit_repo
run_case duplicate-floor v2.4.0 "$repo" 2

# Floor-bearing tree missing the workflow the floor points at — even a tag
# exactly at the floor must not pass.
init_repo floor-without-workflow
write_scaffold 'const minWorkflowTag = "v2.3.0"'
commit_repo
run_case floor-without-workflow v2.3.0 "$repo" 2

# Multi-floor cases: the Go floor plus the analyzer floor
# (minAnalyzerWorkflowTag), exercising per-floor validation and the
# analyzer-inputs proof.

# Dual-floor repo mirroring the real repository's history: the Go floor tag
# predates the analyzer inputs, the analyzer floor tag ships them, and the
# tree's workflow defines the analyzer inputs (required in any tree bearing
# minAnalyzerWorkflowTag).
init_repo dual-floor
write_scaffold 'const minWorkflowTag = "v2.3.0"
const minAnalyzerWorkflowTag = "v2.7.0"'
write_workflow
commit_repo
git -C "$repo" tag v2.3.0
write_workflow_with_analyzer_inputs
commit_repo
git -C "$repo" tag v2.7.0
dual_floor_repo="$repo"

run_case below-analyzer-floor v2.6.9 "$dual_floor_repo" 1
run_case analyzer-at-floor v2.7.0 "$dual_floor_repo" 0
run_case above-both-floors v2.8.0 "$dual_floor_repo" 0

# Above both floors, but the analyzer floor tag does not exist; the Go
# floor tag does, so the failure can only come from the analyzer floor.
init_repo dual-floor-no-analyzer-tag
write_scaffold 'const minWorkflowTag = "v2.3.0"
const minAnalyzerWorkflowTag = "v2.7.0"'
write_workflow_with_analyzer_inputs
commit_repo
git -C "$repo" tag v2.3.0
run_case above-both-missing-analyzer-floor-tag v2.8.0 "$repo" 1

# Above both floors with both tags present, but the analyzer floor tag
# points at a workflow that predates the analyzer inputs.
init_repo analyzer-tag-without-inputs
write_scaffold 'const minWorkflowTag = "v2.3.0"
const minAnalyzerWorkflowTag = "v2.7.0"'
write_workflow
commit_repo
git -C "$repo" tag v2.3.0
git -C "$repo" tag v2.7.0
write_workflow_with_analyzer_inputs
commit_repo
run_case analyzer-floor-tag-without-analyzer-inputs v2.8.0 "$repo" 1

# Tree bearing the analyzer floor whose workflow never defines the analyzer
# inputs: repository-state failure regardless of the requested tag.
init_repo tree-without-analyzer-inputs
write_scaffold 'const minWorkflowTag = "v2.3.0"
const minAnalyzerWorkflowTag = "v2.7.0"'
write_workflow
commit_repo
run_case tree-without-analyzer-inputs v2.7.0 "$repo" 2

# Second floor below the tag: the Go floor is fully satisfied (its tag
# exists and contains the workflow), so the exit-1 failure can only come
# from the second declaration — a validator that ignored
# minAnalyzerWorkflowTag would pass this run.
init_repo second-floor-below-tag
write_scaffold 'const minWorkflowTag = "v2.3.0"
const minAnalyzerWorkflowTag = "v2.6.0"'
write_workflow_with_analyzer_inputs
commit_repo
git -C "$repo" tag v2.3.0
run_case second-floor-below-tag v2.6.5 "$repo" 1

# Malformed analyzer floor value in the second declaration.
init_repo malformed-analyzer-floor
write_scaffold 'const minWorkflowTag = "v2.3.0"
const minAnalyzerWorkflowTag = "banana"'
write_workflow_with_analyzer_inputs
commit_repo
run_case malformed-analyzer-floor v2.4.0 "$repo" 2

# Gate-floor cases: minGateWorkflowTag's proof is the reusable gate
# workflow, in the tree and at the floor tag.

write_gate_workflow() {
  mkdir -p "$repo/.github/workflows"
  printf 'name: Reusable Gaze Gate\n' >"$repo/$gate_workflow_file"
}

# Triple-floor repo: the gate floor tag ships the gate workflow.
init_repo triple-floor
write_scaffold 'const minWorkflowTag = "v2.3.0"
const minAnalyzerWorkflowTag = "v2.7.0"
const minGateWorkflowTag = "v2.11.0"'
write_workflow_with_analyzer_inputs
commit_repo
git -C "$repo" tag v2.3.0
git -C "$repo" tag v2.7.0
write_gate_workflow
commit_repo
git -C "$repo" tag v2.11.0
triple_floor_repo="$repo"

run_case below-gate-floor v2.10.1 "$triple_floor_repo" 1
run_case gate-at-floor v2.11.0 "$triple_floor_repo" 0
run_case above-all-floors v2.12.0 "$triple_floor_repo" 0

# Above the gate floor, but the gate floor tag predates the gate workflow.
init_repo gate-tag-without-gate-workflow
write_scaffold 'const minWorkflowTag = "v2.3.0"
const minAnalyzerWorkflowTag = "v2.7.0"
const minGateWorkflowTag = "v2.11.0"'
write_workflow_with_analyzer_inputs
commit_repo
git -C "$repo" tag v2.3.0
git -C "$repo" tag v2.7.0
git -C "$repo" tag v2.11.0
write_gate_workflow
commit_repo
run_case gate-floor-tag-without-gate-workflow v2.12.0 "$repo" 1

# Tree bearing the gate floor without the gate workflow: repository-state
# failure even at the floor.
init_repo tree-without-gate-workflow
write_scaffold 'const minWorkflowTag = "v2.3.0"
const minGateWorkflowTag = "v2.11.0"'
write_workflow
commit_repo
run_case tree-without-gate-workflow v2.11.0 "$repo" 2

printf 'workflow-floor and repository-state validation passed: 27 cases\n'
