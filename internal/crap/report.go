// Package crap computes CRAP scores for Go functions.
package crap

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"

	"github.com/unbound-force/gaze/v2/internal/report"
	"github.com/unbound-force/gaze/v2/internal/taxonomy"
)

// WriteJSON writes the CRAP report as formatted JSON to w.
// Returns nil on success, or an error if JSON encoding fails.
func WriteJSON(w io.Writer, report *Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

// crapJSONWithChangeGate is the JSON envelope when --gate-on-change is active.
type crapJSONWithChangeGate struct {
	Scores           []Score                 `json:"scores"`
	Summary          Summary                 `json:"summary"`
	ChangedFunctions []ChangedFunction       `json:"changed_functions"`
	ChangedSummary   ChangedFunctionsSummary `json:"changed_functions_summary"`
}

// WriteJSONWithChangeGate writes the CRAP report as JSON with the
// changed_functions section appended.
func WriteJSONWithChangeGate(w io.Writer, report *Report, cgr *ChangeGateResult) error {
	out := crapJSONWithChangeGate{
		Scores:         report.Scores,
		Summary:        report.Summary,
		ChangedSummary: cgr.Summary,
	}
	if cgr.ChangedFunctions != nil {
		out.ChangedFunctions = cgr.ChangedFunctions
	} else {
		out.ChangedFunctions = []ChangedFunction{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// writeScoreTable builds and writes the CRAP score table with
// threshold markers and color styling.
func writeScoreTable(w io.Writer, sorted []Score, threshold float64, styles report.Styles) {
	rows := make([][]string, 0, len(sorted))
	for _, s := range sorted {
		marker := ""
		if s.CRAP >= threshold {
			marker = " *"
		}
		file := shortenPath(s.File)
		rows = append(rows, []string{
			fmt.Sprintf("%.1f%s", s.CRAP, marker),
			fmt.Sprintf("%d", s.Complexity),
			fmt.Sprintf("%.1f%%", s.LineCoverage),
			s.Function,
			fmt.Sprintf("%s:%d", file, s.Line),
		})
	}

	t := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(styles.Border).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return styles.Header
			}
			if col == 0 && row >= 0 && row < len(sorted) {
				if sorted[row].CRAP >= threshold {
					return styles.CRAPBad
				}
				return styles.CRAPGood
			}
			return lipgloss.NewStyle()
		}).
		Headers("CRAP", "COMPLEXITY", "COVERAGE", "FUNCTION", "FILE").
		Rows(rows...)

	_, _ = fmt.Fprintln(w, t)
}

// writeSummarySection writes the summary statistics section including
// CRAPload, GazeCRAP threshold, and GazeCRAPload (when available).
func writeSummarySection(w io.Writer, summary Summary, styles report.Styles) {
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, styles.Header.Render("--- Summary ---"))
	_, _ = fmt.Fprintf(w, "%s  %d\n", styles.SummaryLabel.Render("Functions analyzed:"), summary.TotalFunctions)
	_, _ = fmt.Fprintf(w, "%s  %.1f\n", styles.SummaryLabel.Render("Avg complexity:"), summary.AvgComplexity)
	_, _ = fmt.Fprintf(w, "%s  %.1f%%\n", styles.SummaryLabel.Render("Avg line coverage:"), summary.AvgLineCoverage)
	_, _ = fmt.Fprintf(w, "%s  %.1f\n", styles.SummaryLabel.Render("Avg CRAP score:"), summary.AvgCRAP)
	_, _ = fmt.Fprintf(w, "%s  %.0f\n", styles.SummaryLabel.Render("CRAP threshold:"), summary.CRAPThreshold)

	craploadStr := fmt.Sprintf("%d", summary.CRAPload)
	if summary.CRAPload > 0 {
		craploadStr = styles.CRAPBad.Render(craploadStr) + styles.Muted.Render(" (functions at or above threshold)")
	}
	_, _ = fmt.Fprintf(w, "%s  %s\n", styles.SummaryLabel.Render("CRAPload:"), craploadStr)

	if summary.GazeCRAPload != nil && summary.GazeCRAPThreshold != nil {
		_, _ = fmt.Fprintf(w, "%s  %.0f\n", styles.SummaryLabel.Render("GazeCRAP threshold:"), *summary.GazeCRAPThreshold)
		gazeCRAPloadStr := fmt.Sprintf("%d", *summary.GazeCRAPload)
		if *summary.GazeCRAPload > 0 {
			gazeCRAPloadStr = styles.CRAPBad.Render(gazeCRAPloadStr) + styles.Muted.Render(" (functions at or above threshold)")
		}
		_, _ = fmt.Fprintf(w, "%s  %s\n", styles.SummaryLabel.Render("GazeCRAPload:"), gazeCRAPloadStr)
	}
}

// writeQuadrantSection writes the quadrant breakdown section.
func writeQuadrantSection(w io.Writer, counts map[Quadrant]int, styles report.Styles) {
	if len(counts) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, styles.Header.Render("--- Quadrant Breakdown ---"))
	for _, q := range []Quadrant{Q1Safe, Q2ComplexButTested, Q3SimpleButUnderspecified, Q4Dangerous} {
		count := counts[q]
		_, _ = fmt.Fprintf(w, "  %-30s  %d\n", string(q), count)
	}
}

// Text-report width constraint for the SSA diagnostics section: report
// output must fit 80-column terminals (repo convention). Columns are
// counted in runes — the closest stdlib approximation of display width
// (e.g. the "…" truncation marker is one column).
const ssaDiagMaxCols = 80

// Row prefixes for the degraded-packages list: ssaDiagRowPrefix starts
// each entry, ssaDiagRowIndent aligns wrapped continuations under the
// package name.
const (
	ssaDiagRowPrefix = "    - "
	ssaDiagRowIndent = "      "
)

// writeSSADiagnosticsRow writes one degraded-package row to w at the
// section's fixed geometry: ssaDiagRowPrefix starts the entry,
// continuations align under the package name (ssaDiagRowIndent), and
// the row wraps at ssaDiagMaxCols columns (spec 041 T021).
func writeSSADiagnosticsRow(w io.Writer, text string) {
	writeWrappedRow(w, ssaDiagRowPrefix, ssaDiagRowIndent, text, ssaDiagMaxCols)
}

// writeWrappedRow writes text to w with prefix on the first physical
// line and indent on each continuation line, wrapping at maxCols
// display columns. Columns are counted in runes — the closest
// stdlib approximation of terminal width (the "…" truncation marker is
// one column). Breaks prefer the rightmost space in the window; the
// space is consumed as the line break. A window without a usable space
// hard-breaks at the column limit so no information is silently
// dropped. An empty text still emits the prefix line so the visible
// row count matches the section header's package count.
func writeWrappedRow(w io.Writer, prefix, indent, text string, maxCols int) {
	runes := []rune(text)
	if len(runes) == 0 {
		_, _ = fmt.Fprintf(w, "%s\n", prefix)
		return
	}
	pos := 0
	for pos < len(runes) {
		width := maxCols - utf8.RuneCountInString(prefix)
		if width < 1 {
			// Defensive: a prefix at least as wide as the limit must
			// still make progress.
			width = 1
		}
		end := pos + width
		if end >= len(runes) {
			_, _ = fmt.Fprintf(w, "%s%s\n", prefix, string(runes[pos:]))
			return
		}
		// Rightmost space strictly inside the window gives the
		// cleanest break.
		brk := -1
		for j := end - 1; j > pos; j-- {
			if runes[j] == ' ' {
				brk = j
				break
			}
		}
		if brk > pos {
			_, _ = fmt.Fprintf(w, "%s%s\n", prefix, string(runes[pos:brk]))
			pos = brk + 1
		} else {
			// No space in the window: hard-break at the column limit.
			_, _ = fmt.Fprintf(w, "%s%s\n", prefix, string(runes[pos:end]))
			pos = end
		}
		prefix = indent
	}
}

// writeSSADiagnostics writes an SSA degradation warning when
// packages had SSA construction failures. Each row pairs the package
// with its sanitized degradation cause as "<package>: <cause>"
// (specs/041-ssa-go127-degradation/contracts/cause-format.md, FR-005);
// a cause-less entry — details absent, misaligned with the packages
// list, or empty — falls back to the package name alone, never a
// dangling ": ". Rows wrap at 80 columns (writeSSADiagnosticsRow).
func writeSSADiagnostics(w io.Writer, degradedPkgs []string, details []taxonomy.SSADegradedPackage, styles report.Styles) {
	if len(degradedPkgs) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintf(w, "  ⚠ SSA construction failed for %d package(s):\n", len(degradedPkgs))
	for i, pkg := range degradedPkgs {
		cause := ""
		if i < len(details) {
			cause = details[i].Cause
		}
		row := pkg
		if cause != "" {
			row = pkg + ": " + cause
		}
		writeSSADiagnosticsRow(w, row)
	}
	_, _ = fmt.Fprintln(w, styles.Muted.Render("  Contract coverage and GazeCRAP metrics are partial."))
}

// Row geometry for the all-degraded header notice (spec 041 T027):
// allDegradedPrefix starts the notice with the ⚠ marker at the same
// indent as the per-package section header, and allDegradedIndent
// aligns wrapped continuations under the notice text.
const (
	allDegradedPrefix = "  ⚠ "
	allDegradedIndent = "    "
)

// allDegradedNotice is the contractually fixed all-degraded wording
// (specs/041-ssa-go127-degradation/contracts/all-degraded.md, FR-008).
// It states all three required points — SSA is degraded in all
// packages, contract coverage and GazeCRAP are unavailable, and the
// reason is a tooling limitation, not a coverage gap — so it is a
// constant rather than call-site prose: the exact phrasing is the
// contract, and variations that drop any point violate FR-008.
const allDegradedNotice = "SSA analysis degraded in all packages — contract coverage and GazeCRAP are unavailable due to a tooling limitation, not a coverage gap."

// writeAllDegradedHeader writes the header-level tooling-limitation
// notice immediately before the summary section when SSA construction
// failed for every analyzed package (specs/041-ssa-go127-degradation/
// contracts/all-degraded.md, FR-008). The notice is the distinct
// header-level flag; the per-package list with causes keeps rendering
// in writeSSADiagnostics in its existing position after the summary.
// Nothing is emitted when allDegraded is false (FR-010) — not even the
// leading blank line — so partial, healthy, and external-analyzer runs
// keep byte-identical output. Like every text-report row, the notice
// wraps at ssaDiagMaxCols columns.
func writeAllDegradedHeader(w io.Writer, allDegraded bool) {
	if !allDegraded {
		return
	}
	_, _ = fmt.Fprintln(w)
	writeWrappedRow(w, allDegradedPrefix, allDegradedIndent, allDegradedNotice, ssaDiagMaxCols)
}

// writeRemediationSection writes the remediation breakdown section
// showing how many functions need each type of fix.
func writeRemediationSection(w io.Writer, counts map[FixStrategy]int, styles report.Styles) {
	if len(counts) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, styles.Header.Render("--- Remediation Breakdown ---"))
	for _, fs := range []FixStrategy{FixDecompose, FixAddTests, FixAddAssertions, FixDecomposeAndTest} {
		count := counts[fs]
		if count > 0 {
			_, _ = fmt.Fprintf(w, "  %-20s  %d\n", string(fs), count)
		}
	}
}

// writeWorstSection writes the worst offenders section with
// threshold-based coloring and fix strategy labels.
func writeWorstSection(w io.Writer, worst []Score, threshold float64, styles report.Styles) {
	if len(worst) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, styles.Header.Render(
		fmt.Sprintf("--- Worst Offenders (top %d by CRAP) ---", len(worst))))
	for i, s := range worst {
		score := fmt.Sprintf("%.1f", s.CRAP)
		if s.CRAP >= threshold {
			score = styles.CRAPBad.Render(score)
		} else {
			score = styles.CRAPGood.Render(score)
		}
		strategyLabel := ""
		if s.FixStrategy != nil {
			strategyLabel = fmt.Sprintf(" [%s]", *s.FixStrategy)
		}
		reasonLabel := ""
		if s.ContractCoverageReason != nil {
			if *s.ContractCoverageReason == "all_effects_ambiguous" && s.EffectConfidenceRange != nil {
				reasonLabel = fmt.Sprintf(" (all effects ambiguous, confidence %d-%d)",
					s.EffectConfidenceRange[0], s.EffectConfidenceRange[1])
			} else {
				reasonLabel = fmt.Sprintf(" (%s)", *s.ContractCoverageReason)
			}
		}
		_, _ = fmt.Fprintf(w, "  %d. %s  %s%s%s  %s\n",
			i+1, score, s.Function, strategyLabel, reasonLabel,
			styles.Muted.Render(fmt.Sprintf("(%s:%d)", shortenPath(s.File), s.Line)))
	}
}

// WriteText writes the CRAP report as human-readable styled text to w.
// Returns nil on success, or an error if writing to w fails.
func WriteText(w io.Writer, rpt *Report) error {
	styles := report.DefaultStyles()

	if len(rpt.Scores) == 0 {
		_, _ = fmt.Fprintln(w, styles.Muted.Render("No functions analyzed."))
		return nil
	}

	sorted := make([]Score, len(rpt.Scores))
	copy(sorted, rpt.Scores)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].CRAP > sorted[j].CRAP
	})

	threshold := rpt.Summary.CRAPThreshold
	writeScoreTable(w, sorted, threshold, styles)
	writeAllDegradedHeader(w, rpt.Summary.SSAAllDegraded)
	writeSummarySection(w, rpt.Summary, styles)
	writeSSADiagnostics(w, rpt.Summary.SSADegradedPackages, rpt.Summary.SSADegradedDetails, styles)
	writeQuadrantSection(w, rpt.Summary.QuadrantCounts, styles)
	writeRemediationSection(w, rpt.Summary.FixStrategyCounts, styles)
	writeWorstSection(w, rpt.Summary.WorstCRAP, threshold, styles)

	return nil
}

// shortenPath removes common Go module path prefixes and returns
// a shorter relative-looking path.
func shortenPath(path string) string {
	// Find the last occurrence of a known directory marker.
	markers := []string{"/internal/", "/cmd/", "/pkg/"}
	for _, m := range markers {
		if idx := strings.LastIndex(path, m); idx >= 0 {
			return path[idx+1:]
		}
	}

	// Fall back to just the filename.
	parts := strings.Split(path, "/")
	if len(parts) > 3 {
		return strings.Join(parts[len(parts)-3:], "/")
	}
	return path
}
