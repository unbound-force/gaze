#!/usr/bin/env bash
#
# Release-time consistency check between the tag being released and the
# workflow floors embedded in `gaze init --ci`.
#
# `gaze init --ci` pins the scaffolded CI workflow to the gaze release tag
# and rejects tags below the floor constants declared in
# internal/scaffold/scaffold.go -- one floor per CI variant:
# minWorkflowTag for the Go variant, minAnalyzerWorkflowTag for the
# Node/Python variants whose templates pass analyzer inputs that first
# ship at that floor, and minGateWorkflowTag for the PR gate workflow
# that `gaze init --ci` writes next to the AI report. A release below any
# floor would ship a binary that fails its own --ci validation (or, for
# the gate floor, never scaffolds its gate); a release above a floor
# presumes the floor tag exists and contains the reusable workflow (and,
# for the analyzer floor, that the workflow defines the analyzer inputs;
# for the gate floor, that the tag contains the reusable gate workflow).
# This script fails the release workflow when any of those invariants
# break.
#
# Floor discovery is shape-based: every declaration following the
# min...Tag naming convention is parsed and validated, so a floor added
# later is governed automatically. The gate never loosens to "at most one
# floor".
#
# Usage: validate-workflow-floor.sh -- <release-tag> [repo-root]
#   <release-tag>  the tag being released (strict vX.Y.Z[-prerelease] form)
#   [repo-root]    repository root to validate against (default: .)
#
# Exits:
#   0  tag is consistent with every floor, or the tree predates floor governance
#   1  validation failure (tag below a floor; a floor tag missing or
#      incomplete, or, for the analyzer floor, lacking the analyzer inputs,
#      or, for the gate floor, lacking the reusable gate workflow)
#   2  usage error, malformed release tag, or malformed repository state
#      (duplicate or malformed floor declarations; unreadable scaffold.go;
#      floor-bearing tree missing the reusable workflow, the analyzer
#      inputs, or, when it bears the gate floor, the reusable gate workflow)

set -euo pipefail
export LC_ALL=C

if [[ "${1:-}" != "--" || $# -lt 2 || $# -gt 3 ]]; then
  printf 'usage: %s -- <release-tag> [repo-root]\n' "$0" >&2
  exit 2
fi

release_tag="$2"
repo_root="${3:-.}"
scaffold_go="$repo_root/internal/scaffold/scaffold.go"
workflow_path=".github/workflows/reusable_gaze_ai_report.yml"
# The analyzer floor is identified by its conventional constant name; its
# proof is the analyzer: input key in the reusable workflow (the five
# analyzer inputs shipped atomically in one release, so one key proves it).
analyzer_floor_name="minAnalyzerWorkflowTag"
analyzer_input_pattern='^[[:space:]]*analyzer:'
# The gate floor is identified by its conventional constant name; its proof
# is the reusable gate workflow file.
gate_floor_name="minGateWorkflowTag"
gate_workflow_path=".github/workflows/reusable_gaze_gate.yml"

# parse_release <tag> sets parsed_major, parsed_minor, parsed_patch, and
# parsed_pre globals; returns 1 for any tag that is not strict canonical
# semver (no leading zeros, pre-release suffix of non-empty dot-separated
# identifiers, mirroring x/mod/semver's IsValid rejection of malformed
# pre-release identifiers such as empty dot-separated segments).
parse_release() {
  if [[ ! "$1" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$ ]]; then
    return 1
  fi
  parsed_major="${BASH_REMATCH[1]}"
  parsed_minor="${BASH_REMATCH[2]}"
  parsed_patch="${BASH_REMATCH[3]}"
  parsed_pre="${BASH_REMATCH[4]-}"
}

# compare_number <a> <b> prints -1, 0, or 1 for the numeric ordering of a
# relative to b.
compare_number() {
  if (( $1 < $2 )); then
    printf '%s\n' -1
  elif (( $1 > $2 )); then
    printf '%s\n' 1
  else
    printf '%s\n' 0
  fi
}

# compare_release <tag-a> <tag-b> prints -1, 0, or 1: the semver precedence
# of tag-a relative to tag-b. A pre-release of a version sorts below the
# canonical release; two pre-releases of the same version compare lexically,
# which is correct here because the floors are rejected below unless
# canonical, so at most one operand (the release tag) can carry a
# pre-release suffix.
compare_release() {
  parse_release "$1"
  local a_major="$parsed_major" a_minor="$parsed_minor" a_patch="$parsed_patch" a_pre="$parsed_pre"
  parse_release "$2"
  local b_major="$parsed_major" b_minor="$parsed_minor" b_patch="$parsed_patch" b_pre="$parsed_pre"
  local result
  result="$(compare_number "$a_major" "$b_major")"
  if [[ "$result" != 0 ]]; then
    printf '%s\n' "$result"
    return 0
  fi
  result="$(compare_number "$a_minor" "$b_minor")"
  if [[ "$result" != 0 ]]; then
    printf '%s\n' "$result"
    return 0
  fi
  result="$(compare_number "$a_patch" "$b_patch")"
  if [[ "$result" != 0 ]]; then
    printf '%s\n' "$result"
    return 0
  fi
  if [[ -n "$a_pre" || -n "$b_pre" ]]; then
    if [[ "$a_pre" == "$b_pre" ]]; then
      printf '%s\n' 0
    elif [[ -z "$a_pre" ]]; then
      printf '%s\n' 1
    elif [[ -z "$b_pre" ]]; then
      printf '%s\n' -1
    elif [[ "$a_pre" < "$b_pre" ]]; then
      printf '%s\n' -1
    else
      printf '%s\n' 1
    fi
    return 0
  fi
  printf '%s\n' 0
}

if ! parse_release "$release_tag"; then
  printf 'invalid release tag: %s\n' "$release_tag" >&2
  exit 2
fi

# Discover every floor declaration from the source of truth. The values are
# never duplicated here: this script greps internal/scaffold/scaffold.go so
# the gate and the scaffold cannot drift apart. Discovery follows the
# min...Tag naming convention instead of an enumerated name list, so a
# floor constant added later is validated automatically; the gate never
# loosens to "at most one floor".
floor_names=()
floor_values=()
if [[ -f "$scaffold_go" ]]; then
  matches_file="$(mktemp)"
  trap 'rm -f "$matches_file"' EXIT
  grep_status=0
  grep -E '^[[:space:]]*const min[A-Za-z]*Tag = "[^"]*"' "$scaffold_go" >"$matches_file" || grep_status=$?
  if (( grep_status > 1 )); then
    printf '::error::could not read %s to extract the workflow floors (grep status %d)\n' "$scaffold_go" "$grep_status"
    exit 2
  fi
  floor_pattern='^[[:space:]]*const (min[A-Za-z]*Tag) = "([^"]*)"'
  while IFS= read -r floor_line; do
    if [[ "$floor_line" =~ $floor_pattern ]]; then
      floor_names+=("${BASH_REMATCH[1]}")
      floor_values+=("${BASH_REMATCH[2]}")
    else
      # Fail closed if the discovery grep and this parser ever disagree:
      # silently dropping a matched declaration would loosen the gate.
      printf '::error::failed to parse floor declaration in %s: %s\n' "$scaffold_go" "$floor_line"
      exit 2
    fi
  done <"$matches_file"
fi
if [[ ${#floor_names[@]} -eq 0 ]]; then
  printf '::notice::no min...Tag workflow-floor constant in internal/scaffold/scaffold.go; tree predates workflow-floor governance, skipping\n'
  exit 0
fi

# A floor name declared more than once is ambiguous repository state.
for (( i=0; i<${#floor_names[@]}; i++ )); do
  for (( j=i+1; j<${#floor_names[@]}; j++ )); do
    if [[ "${floor_names[i]}" == "${floor_names[j]}" ]]; then
      printf '::error::duplicate floor declaration %s in internal/scaffold/scaffold.go\n' "${floor_names[i]}"
      exit 2
    fi
  done
done

# Every floor value must be a canonical release tag.
for (( i=0; i<${#floor_names[@]}; i++ )); do
  if ! parse_release "${floor_values[i]}"; then
    printf '::error::malformed %s value in internal/scaffold/scaffold.go: %s\n' "${floor_names[i]}" "${floor_values[i]}"
    exit 2
  fi
  if [[ -n "$parsed_pre" ]]; then
    printf '::error::workflow floor must be a canonical release tag, found pre-release %s value: %s\n' "${floor_names[i]}" "${floor_values[i]}"
    exit 2
  fi
done

# A floor-bearing tree must ship the workflow the floors point at.
if [[ ! -f "$repo_root/$workflow_path" ]]; then
  printf '::error::floor-bearing tree must contain %s\n' "$workflow_path"
  exit 2
fi

# A tree bearing the analyzer floor must itself define the analyzer inputs
# its Node/Python templates pass -- the per-floor analog of the
# workflow-presence check above, and the only proof for the
# release-equals-analyzer-floor case, where no tag-level check runs.
has_analyzer_floor=false
has_gate_floor=false
for (( i=0; i<${#floor_names[@]}; i++ )); do
  if [[ "${floor_names[i]}" == "$analyzer_floor_name" ]]; then
    has_analyzer_floor=true
  fi
  if [[ "${floor_names[i]}" == "$gate_floor_name" ]]; then
    has_gate_floor=true
  fi
done
if [[ "$has_analyzer_floor" == true ]] &&
  ! grep -Eq "$analyzer_input_pattern" "$repo_root/$workflow_path"; then
  printf '::error::tree bearing %s must define the analyzer inputs (analyzer: input key) in %s\n' "$analyzer_floor_name" "$workflow_path"
  exit 2
fi
if [[ "$has_gate_floor" == true && ! -f "$repo_root/$gate_workflow_path" ]]; then
  printf '::error::tree bearing %s must contain %s\n' "$gate_floor_name" "$gate_workflow_path"
  exit 2
fi

# Validate every floor against the release tag: below -- the released
# binary would fail its own --ci validation; at -- this release ships what
# the floor points at; above -- the floor tag must exist and contain the
# workflow (and, for the analyzer floor, define the analyzer inputs),
# proving the scaffold's pin has something real to point at.
for (( i=0; i<${#floor_names[@]}; i++ )); do
  floor_name="${floor_names[i]}"
  floor="${floor_values[i]}"
  precedence="$(compare_release "$release_tag" "$floor")"
  if [[ "$precedence" == "-1" ]]; then
    printf '::error::release tag %s is below the workflow floor %s (%s): the released binary would fail its own --ci validation\n' "$release_tag" "$floor" "$floor_name"
    exit 1
  fi
  if [[ "$precedence" == "0" ]]; then
    printf 'release tag %s is the workflow floor %s (%s) and ships what it points at\n' "$release_tag" "$floor" "$floor_name"
    continue
  fi
  if ! git -C "$repo_root" rev-parse -q --verify "refs/tags/$floor" >/dev/null; then
    printf '::error::release tag %s exceeds the workflow floor %s (%s), but tag %s does not exist in the repository\n' "$release_tag" "$floor" "$floor_name" "$floor"
    exit 1
  fi
  if ! floor_workflow="$(git -C "$repo_root" show "$floor:$workflow_path" 2>/dev/null)"; then
    printf '::error::release tag %s exceeds the workflow floor %s (%s), but tag %s does not contain %s\n' "$release_tag" "$floor" "$floor_name" "$floor" "$workflow_path"
    exit 1
  fi
  if [[ "$floor_name" == "$analyzer_floor_name" ]] &&
    ! grep -Eq "$analyzer_input_pattern" <<<"$floor_workflow"; then
    printf '::error::release tag %s exceeds the analyzer workflow floor %s (%s), but the workflow at tag %s does not define the analyzer inputs (analyzer: input key)\n' "$release_tag" "$floor" "$floor_name" "$floor"
    exit 1
  fi
  if [[ "$floor_name" == "$gate_floor_name" ]] &&
    ! git -C "$repo_root" cat-file -e "$floor:$gate_workflow_path" 2>/dev/null; then
    printf '::error::release tag %s exceeds the gate workflow floor %s (%s), but tag %s does not contain %s\n' "$release_tag" "$floor" "$floor_name" "$floor" "$gate_workflow_path"
    exit 1
  fi
  printf 'release tag %s is above workflow floor %s (%s); floor tag exists and contains %s\n' "$release_tag" "$floor" "$floor_name" "$workflow_path"
done

exit 0
