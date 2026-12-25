package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/unbound-force/gaze/v2/internal/aireport"
	"github.com/unbound-force/gaze/v2/internal/crap"
)

// Tests for the --analysis-root flag of
// openspec/changes/analysis-root-argument (requirements AR-FR-001,
// AR-FR-002, AR-FR-005, and AR-FR-006): resolveAnalysisRoot and its
// diagnostic rendering (task 1.1, design D2), the cobra flag registration
// on gaze crap/quality/report (task 1.2, design D1/D5), the runCrap wiring
// that threads an explicitly set root through crapParams (task 3.1,
// design D2), the runQuality wiring that resolves the root on both
// the native and external paths (task 4.1, design D2/D4), and the
// resolveReportModuleDir wiring that substitutes the resolved root for
// the working-directory seed (task 5.1, design D2).
// The helper is pure with respect to cobra: the
// omitted-vs-explicitly-empty distinction arrives as the explicitlySet
// boolean the command layer derives from
// cmd.Flags().Changed("analysis-root").
// The invocation-config-dir helper of
// openspec/changes/analysis-root-config-from-invocation-dir (design D2,
// AR-FR-004, task 1.1) also lives here: it anchors discovered
// configuration on the invocation directory when --analysis-root
// redirects the analysis.

// TestTruncateForDiagnostic_RuneCap pins the AR-FR-001 diagnostic rendering:
// values at or under maxAnalysisRootRunes pass through unchanged, and longer
// values keep 199 runes plus the ellipsis (the marker counts inside the cap),
// counted in runes — never bytes — so a multibyte value is never cut mid-rune.
func TestTruncateForDiagnostic_RuneCap(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "empty value is unchanged", value: "", want: ""},
		{name: "value under the cap is unchanged", value: strings.Repeat("a", 199), want: strings.Repeat("a", 199)},
		{name: "value at the cap is unchanged with no marker", value: strings.Repeat("a", maxAnalysisRootRunes), want: strings.Repeat("a", maxAnalysisRootRunes)},
		{name: "value one rune over the cap keeps 199 runes plus the ellipsis", value: strings.Repeat("a", 201), want: strings.Repeat("a", 199) + analysisRootEllipsis},
		{name: "three-byte runes are counted as runes", value: strings.Repeat("世", 250), want: strings.Repeat("世", 199) + analysisRootEllipsis},
		{name: "two-byte runes are counted as runes", value: strings.Repeat("é", 250), want: strings.Repeat("é", 199) + analysisRootEllipsis},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := truncateForDiagnostic(tt.value); got != tt.want {
				t.Errorf("truncateForDiagnostic() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestResolveAnalysisRoot_ValidationErrors pins the pre-flight failure modes
// of resolveAnalysisRoot (AR-FR-001): an explicitly empty value fails closed,
// and a non-empty value that is missing, not a directory, unstat-able, or
// over-long fails before any analysis with a diagnostic that names the flag,
// embeds the truncated %q rendering of the offending value, and preserves the
// underlying os.Stat error text where one exists.
func TestResolveAnalysisRoot_ValidationErrors(t *testing.T) {
	tests := []struct {
		name         string
		skipAsRoot   bool
		value        func(t *testing.T) string
		wantExactErr func(value string) string
		wantErrIs    error
		wantContains []string
	}{
		{
			name: "explicitly empty value fails closed",
			value: func(*testing.T) string {
				return ""
			},
			wantExactErr: func(string) string {
				return "--analysis-root was set to an empty value: pass a directory path, " +
					"or omit the flag to analyze the working directory"
			},
		},
		{
			name: "missing path fails pre-flight",
			value: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "does-not-exist")
			},
			wantErrIs:    os.ErrNotExist,
			wantContains: []string{"no such file or directory"},
		},
		{
			name: "path that is a file fails pre-flight",
			value: func(t *testing.T) string {
				file := filepath.Join(t.TempDir(), "cover.out")
				if err := os.WriteFile(file, []byte("mode: set\n"), 0o600); err != nil {
					t.Fatalf("writing fixture file: %v", err)
				}
				return file
			},
			wantExactErr: func(value string) string {
				return fmt.Sprintf("--analysis-root %q: not a directory", value)
			},
		},
		{
			name:       "path that cannot be stat'd fails pre-flight",
			skipAsRoot: true,
			value: func(t *testing.T) string {
				dir := t.TempDir()
				blocked := filepath.Join(dir, "blocked")
				if err := os.Mkdir(blocked, 0o755); err != nil {
					t.Fatalf("creating blocked parent directory: %v", err)
				}
				target := filepath.Join(blocked, "target")
				if err := os.Mkdir(target, 0o755); err != nil {
					t.Fatalf("creating target directory: %v", err)
				}
				// chmod-000 the parent: stat of the child then fails with
				// permission denied for non-root callers, because stat needs
				// search permission on every parent directory (a chmod-000
				// value would itself still be stat-able).
				if err := os.Chmod(blocked, 0o000); err != nil {
					t.Fatalf("removing parent permissions: %v", err)
				}
				t.Cleanup(func() {
					// Restore permissions so t.TempDir's cleanup can
					// remove the tree.
					_ = os.Chmod(blocked, 0o755)
				})
				return target
			},
			wantErrIs:    os.ErrPermission,
			wantContains: []string{"permission denied"},
		},
		{
			name: "over-long ascii value is truncated to 200 runes in the diagnostic",
			value: func(t *testing.T) string {
				// A single 500-byte component exceeds NAME_MAX, so stat
				// fails and the error embeds the truncated rendering.
				return filepath.Join(t.TempDir(), strings.Repeat("a", 500))
			},
			wantContains: []string{"file name too long"},
		},
		{
			name: "over-long multibyte value is truncated by rune count",
			value: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), strings.Repeat("世", 250))
			},
			wantContains: []string{"file name too long"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.skipAsRoot && os.Geteuid() == 0 {
				t.Skip("skipping: running as root; permission bits do not restrict root")
			}
			value := tt.value(t)

			var stderr bytes.Buffer
			root, err := resolveAnalysisRoot(value, true, &stderr)
			if err == nil {
				t.Fatalf("expected an error, got root %q", root)
			}
			if root != "" {
				t.Errorf("root = %q on error, want empty string", root)
			}
			if tt.wantExactErr != nil && err.Error() != tt.wantExactErr(value) {
				t.Errorf("error = %q\nwant   %q", err.Error(), tt.wantExactErr(value))
			}
			for _, substr := range tt.wantContains {
				if !strings.Contains(strings.ToLower(err.Error()), substr) {
					t.Errorf("error %q must contain %q", err.Error(), substr)
				}
			}
			if tt.wantErrIs != nil && !errors.Is(err, tt.wantErrIs) {
				t.Errorf("errors.Is(err, %v) = false for err %v", tt.wantErrIs, err)
			}
			// Every diagnostic embedding a non-empty value uses the
			// truncated, %q-quoted rendering (AR-FR-001).
			if value != "" {
				wantQuoted := fmt.Sprintf("%q", truncateForDiagnostic(value))
				if !strings.Contains(err.Error(), "--analysis-root "+wantQuoted) {
					t.Errorf("error %q must embed --analysis-root %s", err.Error(), wantQuoted)
				}
			}
			if stderr.Len() != 0 {
				t.Errorf("expected no stderr output on the error path, got %q", stderr.String())
			}
		})
	}
}

// canonicalOf returns the canonical form of dir computed the way the
// production resolver does (filepath.Abs then filepath.EvalSymlinks), for
// building test expectations.
func canonicalOf(t *testing.T, dir string) string {
	t.Helper()
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatalf("computing absolute path for %q: %v", dir, err)
	}
	canonical, err := filepath.EvalSymlinks(abs)
	if err != nil {
		t.Fatalf("evaluating symlinks for %q: %v", abs, err)
	}
	return canonical
}

// TestResolveAnalysisRoot_ResolvesCanonicalRoots pins the success paths
// (AR-FR-001): an omitted flag returns the working directory unchanged,
// and an explicitly passed directory — directly or through a symlink —
// returns the canonicalized path, with no warning on stderr.
func TestResolveAnalysisRoot_ResolvesCanonicalRoots(t *testing.T) {
	tests := []struct {
		name  string
		set   bool
		setup func(t *testing.T) (value, wantRoot string)
	}{
		{
			name: "omitted flag returns the working directory",
			set:  false,
			setup: func(t *testing.T) (string, string) {
				cwd, err := os.Getwd()
				if err != nil {
					t.Fatalf("getting working directory: %v", err)
				}
				return "", cwd
			},
		},
		{
			name: "omitted flag ignores the flag value",
			set:  false,
			setup: func(t *testing.T) (string, string) {
				cwd, err := os.Getwd()
				if err != nil {
					t.Fatalf("getting working directory: %v", err)
				}
				return t.TempDir(), cwd
			},
		},
		{
			name: "valid directory returns its canonical path",
			set:  true,
			setup: func(t *testing.T) (string, string) {
				dir := t.TempDir()
				return dir, canonicalOf(t, dir)
			},
		},
		{
			name: "symlinked directory returns the target's canonical path",
			set:  true,
			setup: func(t *testing.T) (string, string) {
				dir := t.TempDir()
				real := filepath.Join(dir, "real")
				if err := os.Mkdir(real, 0o755); err != nil {
					t.Fatalf("creating target directory: %v", err)
				}
				alias := filepath.Join(dir, "alias")
				if err := os.Symlink(real, alias); err != nil {
					t.Fatalf("creating symlink: %v", err)
				}
				// The returned root names the target (canonicalOf(real)),
				// never the alias: the final path component differs, so
				// the equality below proves the symlink was resolved.
				return alias, canonicalOf(t, real)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, wantRoot := tt.setup(t)

			var stderr bytes.Buffer
			root, err := resolveAnalysisRoot(value, tt.set, &stderr)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if root != wantRoot {
				t.Errorf("root = %q, want %q", root, wantRoot)
			}
			if !filepath.IsAbs(root) {
				t.Errorf("root %q must be absolute", root)
			}
			if stderr.Len() != 0 {
				t.Errorf("expected no warning on stderr, got %q", stderr.String())
			}
		})
	}
}

// TestResolveAnalysisRoot_EvalSymlinksFallback pins the degraded path
// (AR-FR-001): when symlink evaluation fails after a successful stat, the
// run proceeds against the Abs path and a warning carrying the same
// truncated, %q-quoted value rendering is written to stderr (or suppressed
// when stderr is nil). evalSymlinks is injected because the failure is
// reachable in production only through a filesystem race.
func TestResolveAnalysisRoot_EvalSymlinksFallback(t *testing.T) {
	injected := errors.New("injected symlink failure")

	t.Run("falls back to the absolute path with a warning", func(t *testing.T) {
		dir := t.TempDir()
		var stderr bytes.Buffer
		root, err := resolveAnalysisRootWithEval(dir, true, &stderr, func(string) (string, error) {
			return "", injected
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		wantAbs, absErr := filepath.Abs(dir)
		if absErr != nil {
			t.Fatalf("computing absolute path: %v", absErr)
		}
		if root != wantAbs {
			t.Errorf("root = %q, want the fallback absolute path %q", root, wantAbs)
		}
		wantWarning := fmt.Sprintf(
			"warning: --analysis-root %q: symlink evaluation failed: %v; using the absolute path as the analysis root\n",
			dir, injected)
		if stderr.String() != wantWarning {
			t.Errorf("stderr warning = %q\nwant             %q", stderr.String(), wantWarning)
		}
	})

	t.Run("warning truncates an over-long value", func(t *testing.T) {
		// A real directory whose path exceeds maxAnalysisRootRunes: the
		// name component stays under NAME_MAX (255 bytes) so the stat
		// pre-flight passes and the run reaches the fallback.
		value := filepath.Join(t.TempDir(), strings.Repeat("d", 250))
		if err := os.Mkdir(value, 0o755); err != nil {
			t.Fatalf("creating over-long directory: %v", err)
		}
		if got := utf8.RuneCountInString(value); got <= maxAnalysisRootRunes {
			t.Fatalf("test bug: fixture path has %d runes, want more than %d", got, maxAnalysisRootRunes)
		}
		var stderr bytes.Buffer
		root, err := resolveAnalysisRootWithEval(value, true, &stderr, func(string) (string, error) {
			return "", injected
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		wantAbs, absErr := filepath.Abs(value)
		if absErr != nil {
			t.Fatalf("computing absolute path: %v", absErr)
		}
		if root != wantAbs {
			t.Errorf("root = %q, want the fallback absolute path %q", root, wantAbs)
		}
		wantWarning := fmt.Sprintf(
			"warning: --analysis-root %q: symlink evaluation failed: %v; using the absolute path as the analysis root\n",
			truncateForDiagnostic(value), injected)
		if stderr.String() != wantWarning {
			t.Errorf("stderr warning = %q\nwant             %q", stderr.String(), wantWarning)
		}
		if quotedFull := fmt.Sprintf("%q", value); strings.Contains(stderr.String(), quotedFull) {
			t.Errorf("warning must not embed the untruncated value %s", quotedFull)
		}
	})

	t.Run("nil stderr does not panic", func(t *testing.T) {
		dir := t.TempDir()
		root, err := resolveAnalysisRootWithEval(dir, true, nil, func(string) (string, error) {
			return "", injected
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		wantAbs, absErr := filepath.Abs(dir)
		if absErr != nil {
			t.Fatalf("computing absolute path: %v", absErr)
		}
		if root != wantAbs {
			t.Errorf("root = %q, want the fallback absolute path %q", root, wantAbs)
		}
	})
}

// ---------------------------------------------------------------------------
// invocation-config-dir helper tests (task 1.1, design D2, AR-FR-004)
// ---------------------------------------------------------------------------

// newInvocationConfigFixture builds the three directories the
// invocation-config-dir derivations run against: a Go module root (go.mod
// present), a nested subdirectory inside it (an invocation directory that
// must walk up), and a scratch directory outside any module (the graceful
// fallback).
func newInvocationConfigFixture(t *testing.T) (root, sub, scratch string) {
	t.Helper()
	root = t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"),
		[]byte("module example.com/invocation\ngo 1.25\n"), 0o600); err != nil {
		t.Fatalf("writing fixture go.mod: %v", err)
	}
	sub = filepath.Join(root, "pkg")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("creating fixture subdirectory: %v", err)
	}
	scratch = t.TempDir()
	return root, sub, scratch
}

// TestInvocationConfigDir_Derivations pins the three derivations of design
// D2 (AR-FR-004): the Go-native path narrows an invocation directory inside
// a module to the module root and degrades to the raw invocation directory
// outside any module (defaults apply — the analysis of the root must not
// fail merely because the reviewer's working directory is a scratch
// directory), while the external path returns the raw invocation directory
// verbatim — sub sits inside the module, so any narrowing would return the
// module root and fail the want. An empty invocation dir — the quality and
// report paths hold no pre-root seed — derives from the working directory,
// so the chdir cases exercise the live os.Getwd of the production wrapper;
// the derived want is expressed from the live cwd so symlinked temp roots
// (macOS) compare exactly.
func TestInvocationConfigDir_Derivations(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T) (invocationDir string, external bool, want string)
	}{
		{
			name: "native path narrows to the enclosing module root",
			run: func(t *testing.T) (string, bool, string) {
				root, sub, _ := newInvocationConfigFixture(t)
				return sub, false, root
			},
		},
		{
			name: "native path degrades to the raw invocation dir outside any module",
			run: func(t *testing.T) (string, bool, string) {
				_, _, scratch := newInvocationConfigFixture(t)
				return scratch, false, scratch
			},
		},
		{
			name: "external path returns the raw invocation dir without narrowing",
			run: func(t *testing.T) (string, bool, string) {
				_, sub, _ := newInvocationConfigFixture(t)
				return sub, true, sub
			},
		},
		{
			name: "empty invocation dir derives from the working directory",
			run: func(t *testing.T) (string, bool, string) {
				_, sub, _ := newInvocationConfigFixture(t)
				t.Chdir(sub)
				cwd, err := os.Getwd()
				if err != nil {
					t.Fatalf("getting working directory: %v", err)
				}
				// The walk-up from the live cwd stops at the
				// fixture root, sub's immediate parent.
				return "", false, filepath.Dir(cwd)
			},
		},
		{
			name: "empty invocation dir external returns the raw working directory",
			run: func(t *testing.T) (string, bool, string) {
				_, sub, _ := newInvocationConfigFixture(t)
				t.Chdir(sub)
				cwd, err := os.Getwd()
				if err != nil {
					t.Fatalf("getting working directory: %v", err)
				}
				// The live cwd is sub itself: a narrowing bug
				// would return the module root instead.
				return "", true, cwd
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			invocationDir, external, want := tt.run(t)
			got, err := invocationConfigDir(invocationDir, external)
			if err != nil {
				t.Fatalf("invocationConfigDir returned error: %v", err)
			}
			if got != want {
				t.Errorf("invocationConfigDir(%q, %t) = %q, want %q", invocationDir, external, got, want)
			}
		})
	}
}

// TestInvocationConfigDir_GetwdFailureFailsRun pins the AR-FR-001-style
// pre-flight failure (design D2): a getwd failure on the empty-seed paths
// fails the run with the wrapped error before any analysis starts, while a
// provided invocation dir short-circuits before getwd is ever consulted —
// the erroring getwd would otherwise fail the run. The scratch dir keeps
// the native walk-up from finding this module's go.mod, so the graceful
// fallback returns the seed verbatim.
func TestInvocationConfigDir_GetwdFailureFailsRun(t *testing.T) {
	injected := errors.New("injected getwd failure")

	t.Run("empty invocation dir fails with the wrapped getwd error", func(t *testing.T) {
		_, err := invocationConfigDirWith("", false, func() (string, error) {
			return "", injected
		})
		if !errors.Is(err, injected) {
			t.Fatalf("expected the error to wrap the injected getwd failure, got %v", err)
		}
		if want := "getting working directory: injected getwd failure"; err.Error() != want {
			t.Errorf("error text = %q, want %q", err.Error(), want)
		}
	})

	t.Run("empty invocation dir fails on the external path too", func(t *testing.T) {
		if _, err := invocationConfigDirWith("", true, func() (string, error) {
			return "", injected
		}); !errors.Is(err, injected) {
			t.Fatalf("expected the error to wrap the injected getwd failure, got %v", err)
		}
	})

	t.Run("provided invocation dir never consults getwd", func(t *testing.T) {
		scratch := t.TempDir()
		dir, err := invocationConfigDirWith(scratch, false, func() (string, error) {
			return "", injected
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dir != scratch {
			t.Errorf("dir = %q, want the scratch invocation dir %q", dir, scratch)
		}
	})

	t.Run("provided invocation dir external never consults getwd", func(t *testing.T) {
		scratch := t.TempDir()
		dir, err := invocationConfigDirWith(scratch, true, func() (string, error) {
			return "", injected
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dir != scratch {
			t.Errorf("dir = %q, want the raw invocation dir %q", dir, scratch)
		}
	})
}

// ---------------------------------------------------------------------------
// --analysis-root cobra registration tests (task 1.2, design D1/D5)
// ---------------------------------------------------------------------------

// TestAnalysisRootFlag_RegisteredOnCrapQualityReport pins the registration
// surface (AR-FR-001): --analysis-root exists on the three analysis commands,
// is visible (not hidden), defaults to empty, and its help text states both
// halves of the design D1 contract — the as-if-cwd semantic for discovered
// inputs and the invocation-directory boundary for explicit file-path flags
// and outputs. The runXxx params-struct tests bypass cobra entirely, so
// dropping the registration or the usage text would otherwise keep the suite
// green (the TestCrapCmd_BaselineRootFlag precedent).
func TestAnalysisRootFlag_RegisteredOnCrapQualityReport(t *testing.T) {
	commands := []struct {
		name   string
		newCmd func() *cobra.Command
	}{
		{"crap", newCrapCmd},
		{"quality", newQualityCmd},
		{"report", newReportCmd},
	}
	for _, tc := range commands {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.newCmd().Flags().Lookup("analysis-root")
			if f == nil {
				t.Fatalf("expected --analysis-root flag on gaze %s", tc.name)
			}
			if f.DefValue != "" {
				t.Errorf("expected default value '', got %q", f.DefValue)
			}
			if f.Hidden {
				t.Error("expected --analysis-root to be visible, not hidden")
			}
			if !strings.Contains(f.Usage, "as if gaze was started there") {
				t.Errorf("expected usage to state the as-if-cwd semantic (design D1), got %q", f.Usage)
			}
			if !strings.Contains(f.Usage, "still resolve from the invocation directory") {
				t.Errorf("expected usage to state that explicit file-path flags and outputs still resolve from the invocation directory (design D1), got %q", f.Usage)
			}
		})
	}
}

// TestAnalysisRootFlag_NotRegisteredOnOtherCommands pins the command-scope
// boundary (AR-FR-001 "Other commands do not gain the flag", design D5):
// gaze analyze, docscan, self-check, init, and schema must reject the flag
// with cobra's unknown-flag error, which requires that it is not registered.
func TestAnalysisRootFlag_NotRegisteredOnOtherCommands(t *testing.T) {
	commands := []struct {
		name   string
		newCmd func() *cobra.Command
	}{
		{"analyze", newAnalyzeCmd},
		{"docscan", newDocscanCmd},
		{"self-check", newSelfCheckCmd},
		{"init", newInitCmd},
		{"schema", newSchemaCmd},
	}
	for _, tc := range commands {
		t.Run(tc.name, func(t *testing.T) {
			if f := tc.newCmd().Flags().Lookup("analysis-root"); f != nil {
				t.Errorf("gaze %s must not register --analysis-root (AR-FR-001, design D5)", tc.name)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// runCrap --analysis-root wiring tests (task 3.1, design D2)
// ---------------------------------------------------------------------------

// analyzeCall records what an injected analyzeFunc received.
type analyzeCall struct {
	called    bool
	moduleDir string
}

// stubAnalyzeCapturing returns an analyzeFunc override that records the
// moduleDir runCrap threaded through and returns the canned stubReport, so
// tests observe the analysis-root substitution without running real
// analysis.
func stubAnalyzeCapturing(call *analyzeCall) func([]string, string, crap.Options) (*crap.Report, error) {
	return func(_ []string, moduleDir string, _ crap.Options) (*crap.Report, error) {
		call.called = true
		call.moduleDir = moduleDir
		return stubReport(), nil
	}
}

// TestRunCrap_AnalysisRootExplicitReachesModuleDir pins the core wiring of
// task 3.1 (design D2): an explicitly set --analysis-root is resolved and
// canonicalized pre-flight and replaces the cwd-seeded moduleDir, so the
// analysis receives the root — not the seed and not the process working
// directory.
func TestRunCrap_AnalysisRootExplicitReachesModuleDir(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"),
		[]byte("module example.com/root\ngo 1.25\n"), 0o600); err != nil {
		t.Fatalf("writing root go.mod: %v", err)
	}

	var call analyzeCall
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:        []string{"./..."},
		format:          "text",
		opts:            crap.DefaultOptions(),
		moduleDir:       "/synthetic-cwd-seed",
		analysisRoot:    root,
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
		analyzeFunc:     stubAnalyzeCapturing(&call),
	})
	if err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}
	if !call.called {
		t.Fatal("expected the injected analyzeFunc to run")
	}
	if want := canonicalOf(t, root); call.moduleDir != want {
		t.Errorf("analysis received moduleDir %q, want the resolved root %q", call.moduleDir, want)
	}
}

// TestRunCrap_AnalysisRootOmittedKeepsCwdSeed pins the omitted-flag half of
// the design D2 byte-identity contract at the runCrap level: with
// analysisRootSet false — the zero value existing test literals carry — a
// leftover analysisRoot value is ignored exactly like cobra's unchanged
// flag, and the moduleDir seed flows through untouched.
func TestRunCrap_AnalysisRootOmittedKeepsCwdSeed(t *testing.T) {
	var call analyzeCall
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:     []string{"./..."},
		format:       "text",
		opts:         crap.DefaultOptions(),
		moduleDir:    "/synthetic-cwd-seed",
		analysisRoot: filepath.Join(t.TempDir(), "does-not-exist"),
		stdout:       &stdout,
		stderr:       &stderr,
		analyzeFunc:  stubAnalyzeCapturing(&call),
	})
	if err != nil {
		t.Fatalf("runCrap returned error: %v", err)
	}
	if !call.called {
		t.Fatal("expected the injected analyzeFunc to run")
	}
	if call.moduleDir != "/synthetic-cwd-seed" {
		t.Errorf("omitted flag must keep the moduleDir seed, got %q", call.moduleDir)
	}
}

// TestRunCrap_AnalysisRootPreFlightFailures pins the AR-FR-001 fail-closed
// rule at the command level: an invalid explicitly-set root fails before
// any analysis runs — the injected analyzeFunc must never be called, and
// nothing may reach stdout.
func TestRunCrap_AnalysisRootPreFlightFailures(t *testing.T) {
	tests := []struct {
		name         string
		analysisRoot func(t *testing.T) string
		wantExactErr func(value string) string
		wantContains []string
	}{
		{
			name: "explicitly empty value fails closed",
			analysisRoot: func(*testing.T) string {
				return ""
			},
			wantExactErr: func(string) string {
				return "--analysis-root was set to an empty value: pass a directory path, " +
					"or omit the flag to analyze the working directory"
			},
		},
		{
			name: "missing path fails before analysis",
			analysisRoot: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "does-not-exist")
			},
			wantContains: []string{"no such file or directory"},
		},
		{
			name: "non-directory value fails before analysis",
			analysisRoot: func(t *testing.T) string {
				file := filepath.Join(t.TempDir(), "cover.out")
				if err := os.WriteFile(file, []byte("mode: set\n"), 0o600); err != nil {
					t.Fatalf("writing fixture file: %v", err)
				}
				return file
			},
			wantExactErr: func(value string) string {
				return fmt.Sprintf("--analysis-root %q: not a directory", value)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := tt.analysisRoot(t)

			var call analyzeCall
			var stdout, stderr bytes.Buffer
			err := runCrap(crapParams{
				patterns:        []string{"./..."},
				format:          "text",
				opts:            crap.DefaultOptions(),
				moduleDir:       t.TempDir(),
				analysisRoot:    value,
				analysisRootSet: true,
				stdout:          &stdout,
				stderr:          &stderr,
				analyzeFunc:     stubAnalyzeCapturing(&call),
			})
			if err == nil {
				t.Fatal("expected a pre-flight error, got nil")
			}
			if call.called {
				t.Error("analysis must not run when the root fails pre-flight (AR-FR-001)")
			}
			if !strings.Contains(err.Error(), "--analysis-root") {
				t.Errorf("error must name the flag: %s", err)
			}
			if tt.wantExactErr != nil && err.Error() != tt.wantExactErr(value) {
				t.Errorf("error = %q\nwant   %q", err.Error(), tt.wantExactErr(value))
			}
			for _, substr := range tt.wantContains {
				if !strings.Contains(strings.ToLower(err.Error()), substr) {
					t.Errorf("error %q must contain %q", err.Error(), substr)
				}
			}
			if stdout.Len() != 0 {
				t.Errorf("nothing may reach stdout before the pre-flight failure, got %q", stdout.String())
			}
		})
	}
}

// TestRunCrap_AnalysisRootNoModuleRootError pins AR-FR-002 for the native
// path: a root with no go.mod at the root or any parent fails with an
// error naming the resolved root and stating no Go module was found there
// — distinguishable from the no-packages-in-module error. Task 3.3 pins
// the hermetic integration; this pins the behavior at the runCrap seam.
func TestRunCrap_AnalysisRootNoModuleRootError(t *testing.T) {
	root := t.TempDir() // no go.mod anywhere up the temp tree

	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:        []string{"./..."},
		format:          "text",
		opts:            crap.DefaultOptions(),
		moduleDir:       "/synthetic-cwd-seed",
		analysisRoot:    root,
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
		// analyzeFunc left nil: the production module-root narrowing runs.
	})
	if err == nil {
		t.Fatal("expected an error for a go.mod-free analysis root")
	}
	if !strings.Contains(err.Error(), "finding module root:") {
		t.Errorf("error must carry the module-root context: %s", err)
	}
	if want := fmt.Sprintf("no go.mod found in %q", canonicalOf(t, root)); !strings.Contains(err.Error(), want) {
		t.Errorf("error must name the resolved root: %s\nwant substring: %s", err, want)
	}
	if strings.Contains(err.Error(), "no functions analyzed") {
		t.Errorf("the no-module-root error must stay distinguishable from a no-packages error: %s", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("nothing may reach stdout before the failure, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("expected no stderr output before the failure, got %q", stderr.String())
	}
}

// TestRunCrap_AnalysisRootValidatedBeforeExternalDiscovery pins the wiring
// order: the --analysis-root pre-flight resolution runs before the
// external-analyzer branch dispatches, so an invalid root fails with the
// root diagnostic rather than an analyzer-discovery error, and no analyzer
// subprocess is spawned.
func TestRunCrap_AnalysisRootValidatedBeforeExternalDiscovery(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runCrap(crapParams{
		patterns:        []string{"./..."},
		format:          "text",
		opts:            crap.DefaultOptions(),
		moduleDir:       t.TempDir(),
		analyzerFlag:    "gaze-analyzer-that-does-not-exist",
		analysisRoot:    filepath.Join(t.TempDir(), "missing-root"),
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err == nil {
		t.Fatal("expected the --analysis-root pre-flight error, got nil")
	}
	if !strings.Contains(err.Error(), "--analysis-root") {
		t.Errorf("the root error must fire before analyzer discovery: %s", err)
	}
	if strings.Contains(err.Error(), "discovering analyzer") {
		t.Errorf("analyzer discovery must not run before the root is validated: %s", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("nothing may reach stdout before the pre-flight failure, got %q", stdout.String())
	}
}

// ---------------------------------------------------------------------------
// runQuality --analysis-root wiring tests (task 4.1, design D2/D4)
// ---------------------------------------------------------------------------

// TestRunQuality_AnalysisRootPreFlightFailures pins the AR-FR-001/002
// fail-closed rule at the runQuality seam: an invalid explicitly-set root
// fails before any analysis runs. Quality has no injected-analysis seam
// like crapParams.analyzeFunc, so ordering is pinned by the error itself:
// the --analysis-root diagnostic fires ahead of loader.ResolvePackagePaths,
// whose go list failures read differently ("resolving package patterns" /
// "no packages found"), and nothing reaches stdout.
func TestRunQuality_AnalysisRootPreFlightFailures(t *testing.T) {
	tests := []struct {
		name         string
		analysisRoot func(t *testing.T) string
		wantExactErr func(value string) string
		wantContains []string
	}{
		{
			name: "explicitly empty value fails closed",
			analysisRoot: func(*testing.T) string {
				return ""
			},
			wantExactErr: func(string) string {
				return "--analysis-root was set to an empty value: pass a directory path, " +
					"or omit the flag to analyze the working directory"
			},
		},
		{
			name: "missing path fails before analysis",
			analysisRoot: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "does-not-exist")
			},
			wantContains: []string{"no such file or directory"},
		},
		{
			name: "non-directory value fails before analysis",
			analysisRoot: func(t *testing.T) string {
				file := filepath.Join(t.TempDir(), "cover.out")
				if err := os.WriteFile(file, []byte("mode: set\n"), 0o600); err != nil {
					t.Fatalf("writing fixture file: %v", err)
				}
				return file
			},
			wantExactErr: func(value string) string {
				return fmt.Sprintf("--analysis-root %q: not a directory", value)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := tt.analysisRoot(t)

			var stdout, stderr bytes.Buffer
			err := runQuality(qualityParams{
				patterns:        []string{"./..."},
				format:          "text",
				analysisRoot:    value,
				analysisRootSet: true,
				stdout:          &stdout,
				stderr:          &stderr,
			})
			if err == nil {
				t.Fatal("expected a pre-flight error, got nil")
			}
			if !strings.Contains(err.Error(), "--analysis-root") {
				t.Errorf("error must name the flag: %s", err)
			}
			if tt.wantExactErr != nil && err.Error() != tt.wantExactErr(value) {
				t.Errorf("error = %q\nwant   %q", err.Error(), tt.wantExactErr(value))
			}
			for _, substr := range tt.wantContains {
				if !strings.Contains(strings.ToLower(err.Error()), substr) {
					t.Errorf("error %q must contain %q", err.Error(), substr)
				}
			}
			if stdout.Len() != 0 {
				t.Errorf("nothing may reach stdout before the pre-flight failure, got %q", stdout.String())
			}
		})
	}
}

// TestRunQuality_AnalysisRootOmittedIgnoresLeftoverValue pins the
// omitted-flag half of the design D2 byte-identity contract at the
// runQuality seam: with analysisRootSet false — the zero value every
// pre-existing test literal carries — a leftover analysisRoot value is
// ignored exactly like cobra's unchanged flag, and resolution seeds from
// the working directory. The pattern matches no packages in any
// environment, so the run always stops at the no-packages gate — never
// with the --analysis-root pre-flight error an ungated flag value would
// produce.
func TestRunQuality_AnalysisRootOmittedIgnoresLeftoverValue(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:     []string{"./no-such-directory/..."},
		format:       "text",
		analysisRoot: filepath.Join(t.TempDir(), "does-not-exist"),
		// analysisRootSet deliberately false — the zero value every
		// pre-existing test literal carries.
		stdout: &stdout,
		stderr: &stderr,
	})
	if err == nil {
		t.Fatal("expected the no-packages failure, got nil")
	}
	if strings.Contains(err.Error(), "--analysis-root") {
		t.Errorf("an omitted flag must ignore the leftover analysisRoot value, got: %s", err)
	}
	if !strings.Contains(err.Error(), "no packages found for patterns") {
		t.Errorf("expected the no-packages gate against the working directory, got: %s", err)
	}
}

// TestRunQuality_AnalysisRootSeedsPatternResolution pins the AR-FR-002
// wiring at the seam: a valid explicitly-set root reaches package-pattern
// resolution, so a module root with zero Go files yields the no-packages
// error against the root. The test runs from the cmd/gaze working
// directory, whose own ./... resolves real packages: a run that consulted
// the working directory instead of the root would proceed past this gate
// into analysis rather than fail here.
func TestRunQuality_AnalysisRootSeedsPatternResolution(t *testing.T) {
	emptyRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(emptyRoot, "go.mod"),
		[]byte("module example.com/empty\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatalf("writing empty module go.mod: %v", err)
	}

	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:        []string{"./..."},
		format:          "text",
		analysisRoot:    emptyRoot,
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err == nil {
		t.Fatal("expected the no-packages error against the empty root module")
	}
	if !strings.Contains(err.Error(), "no packages found for patterns") {
		t.Errorf("pattern resolution must run against the root, got: %s", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("nothing may reach stdout before the failure, got %q", stdout.String())
	}
}

// TestRunQuality_AnalysisRootValidatedBeforeExternalDiscovery pins the
// wiring order on the external path: the --analysis-root pre-flight
// resolution runs inside runQualityWithExternalAnalyzer before the
// external session initializes, so an invalid root fails with the root
// diagnostic rather than an analyzer-discovery error, and no analyzer
// subprocess is spawned.
func TestRunQuality_AnalysisRootValidatedBeforeExternalDiscovery(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runQuality(qualityParams{
		patterns:        []string{"./..."},
		format:          "text",
		analyzerFlag:    "gaze-analyzer-that-does-not-exist",
		analysisRoot:    filepath.Join(t.TempDir(), "missing-root"),
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
	})
	if err == nil {
		t.Fatal("expected the --analysis-root pre-flight error, got nil")
	}
	if !strings.Contains(err.Error(), "--analysis-root") {
		t.Errorf("the root error must fire before analyzer discovery: %s", err)
	}
	if strings.Contains(err.Error(), "discovering analyzer") {
		t.Errorf("analyzer discovery must not run before the root is validated: %s", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("nothing may reach stdout before the pre-flight failure, got %q", stdout.String())
	}
}

// TestQualityCmd_AnalysisRootThreadsThroughRunE pins the cobra wiring
// task 4.1 added to newQualityCmd: the RunE reads
// cmd.Flags().Changed("analysis-root") into qualityParams, so a real
// command invocation with a missing --analysis-root fails pre-flight.
// The params-struct tests bypass cobra entirely and would stay green if
// the threading regressed (the TestAnalysisRootFlag_RegisteredOn...
// precedent).
func TestQualityCmd_AnalysisRootThreadsThroughRunE(t *testing.T) {
	cmd := newQualityCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--analysis-root", filepath.Join(t.TempDir(), "missing-root"), "./..."})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected the --analysis-root pre-flight error through cobra, got nil")
	}
	if !strings.Contains(err.Error(), "--analysis-root") {
		t.Errorf("the cobra-wired run must surface the pre-flight failure, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// resolveReportModuleDir --analysis-root wiring tests (task 5.1, design D2)
// ---------------------------------------------------------------------------

// TestRunReport_AnalysisRootSeedsRunnerModuleDir pins the core wiring of
// task 5.1 (design D2): an explicitly set --analysis-root is resolved and
// canonicalized pre-flight and substitutes for the working-directory seed
// in resolveReportModuleDir, so the runner receives the root as
// RunnerOptions.ModuleDir and the report metadata's module path comes from
// the root's go.mod — never from the invocation directory. The runnerFunc
// seam replaces the pipeline, so the test observes the threading without
// running real analysis.
func TestRunReport_AnalysisRootSeedsRunnerModuleDir(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"),
		[]byte("module example.com/root\ngo 1.25\n"), 0o600); err != nil {
		t.Fatalf("writing root go.mod: %v", err)
	}

	// Run from a scratch invocation directory with no Go source: a run that
	// still seeded from the working directory would fail the module-root
	// walk instead of resolving the root.
	scratch := t.TempDir()
	t.Chdir(scratch)

	var stdout, stderr bytes.Buffer
	var seen aireport.RunnerOptions
	err := runReport(reportParams{
		patterns:        []string{"./..."},
		format:          "json",
		analysisRoot:    root,
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
		runnerFunc: func(opts aireport.RunnerOptions) error {
			seen = opts
			return nil
		},
	})
	if err != nil {
		t.Fatalf("runReport returned error: %v\nstderr:\n%s", err, stderr.String())
	}
	if want := canonicalOf(t, root); seen.ModuleDir != want {
		t.Errorf("RunnerOptions.ModuleDir = %q, want the resolved root %q", seen.ModuleDir, want)
	}
	// reportMetadata derives the module path from go.mod at the module dir
	// (research R7): the root's path proves the metadata flow received the
	// root too, not the invocation directory.
	if seen.Metadata.ModulePath != "example.com/root" {
		t.Errorf("metadata module path = %q, want the root's module path %q",
			seen.Metadata.ModulePath, "example.com/root")
	}
}

// TestRunReport_AnalysisRootPreFlightFailures pins the AR-FR-001/002
// fail-closed rule at the runReport seam: an invalid explicitly-set root
// fails before any analysis runs — the runnerFunc seam must never fire, and
// nothing may reach stdout or stderr. --format=json keeps the run clear of
// text mode's unrelated --ai pre-flight, which runs before module-dir
// resolution.
func TestRunReport_AnalysisRootPreFlightFailures(t *testing.T) {
	tests := []struct {
		name         string
		analysisRoot func(t *testing.T) string
		wantExactErr func(value string) string
		wantContains []string
	}{
		{
			name: "explicitly empty value fails closed",
			analysisRoot: func(*testing.T) string {
				return ""
			},
			wantExactErr: func(string) string {
				return "--analysis-root was set to an empty value: pass a directory path, " +
					"or omit the flag to analyze the working directory"
			},
		},
		{
			name: "missing path fails before analysis",
			analysisRoot: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "does-not-exist")
			},
			wantContains: []string{"no such file or directory"},
		},
		{
			name: "non-directory value fails before analysis",
			analysisRoot: func(t *testing.T) string {
				file := filepath.Join(t.TempDir(), "cover.out")
				if err := os.WriteFile(file, []byte("mode: set\n"), 0o600); err != nil {
					t.Fatalf("writing fixture file: %v", err)
				}
				return file
			},
			wantExactErr: func(value string) string {
				return fmt.Sprintf("--analysis-root %q: not a directory", value)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := tt.analysisRoot(t)

			var runnerCalled bool
			var stdout, stderr bytes.Buffer
			err := runReport(reportParams{
				patterns:        []string{"./..."},
				format:          "json",
				analysisRoot:    value,
				analysisRootSet: true,
				stdout:          &stdout,
				stderr:          &stderr,
				runnerFunc: func(aireport.RunnerOptions) error {
					runnerCalled = true
					return nil
				},
			})
			if err == nil {
				t.Fatal("expected a pre-flight error, got nil")
			}
			if runnerCalled {
				t.Error("the report pipeline must not run when the root fails pre-flight (AR-FR-001)")
			}
			if !strings.Contains(err.Error(), "--analysis-root") {
				t.Errorf("error must name the flag: %s", err)
			}
			if tt.wantExactErr != nil && err.Error() != tt.wantExactErr(value) {
				t.Errorf("error = %q\nwant   %q", err.Error(), tt.wantExactErr(value))
			}
			for _, substr := range tt.wantContains {
				if !strings.Contains(strings.ToLower(err.Error()), substr) {
					t.Errorf("error %q must contain %q", err.Error(), substr)
				}
			}
			if stdout.Len() != 0 {
				t.Errorf("nothing may reach stdout before the pre-flight failure, got %q", stdout.String())
			}
			if stderr.Len() != 0 {
				t.Errorf("nothing may reach stderr before the pre-flight failure, got %q", stderr.String())
			}
		})
	}
}

// TestRunReport_AnalysisRootNoModuleRootError pins AR-FR-002 for the
// Go-native report path: a valid root with no go.mod at the root or any
// parent fails with an error naming the resolved root and stating no Go
// module was found there — distinguishable from a no-packages error. The
// crap seam's sibling is TestRunCrap_AnalysisRootNoModuleRootError.
func TestRunReport_AnalysisRootNoModuleRootError(t *testing.T) {
	root := t.TempDir() // no go.mod anywhere up the temp tree

	var runnerCalled bool
	var stdout, stderr bytes.Buffer
	err := runReport(reportParams{
		patterns:        []string{"./..."},
		format:          "json",
		analysisRoot:    root,
		analysisRootSet: true,
		stdout:          &stdout,
		stderr:          &stderr,
		runnerFunc: func(aireport.RunnerOptions) error {
			runnerCalled = true
			return nil
		},
	})
	if err == nil {
		t.Fatal("expected an error for a go.mod-free analysis root")
	}
	if runnerCalled {
		t.Error("the report pipeline must not run when the root has no Go module")
	}
	if !strings.Contains(err.Error(), "finding module root:") {
		t.Errorf("error must carry the module-root context: %s", err)
	}
	if want := fmt.Sprintf("no go.mod found in %q", canonicalOf(t, root)); !strings.Contains(err.Error(), want) {
		t.Errorf("error must name the resolved root: %s\nwant substring: %s", err, want)
	}
	if strings.Contains(err.Error(), "no packages found") {
		t.Errorf("the no-module-root error must stay distinguishable from a no-packages error: %s", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("nothing may reach stdout before the failure, got %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("expected no stderr output before the failure, got %q", stderr.String())
	}
}

// TestResolveReportModuleDir_AnalysisRootBranches pins the branch behavior
// task 5.1 changed (design D2): the external branch (--analyzer/--language)
// returns the resolved root verbatim — no Go-module requirement
// (report-language-dispatch) — while the Go-native branch narrows with
// loader.FindModuleRoot exactly as with the flag omitted, and an omitted
// flag keeps the cwd seed, ignoring a leftover analysisRoot value exactly
// like cobra's unchanged flag.
func TestResolveReportModuleDir_AnalysisRootBranches(t *testing.T) {
	newModule := func(t *testing.T) string {
		t.Helper()
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "go.mod"),
			[]byte("module example.com/root\ngo 1.25\n"), 0o600); err != nil {
			t.Fatalf("writing root go.mod: %v", err)
		}
		return root
	}

	t.Run("external analyzer branch returns the resolved root verbatim", func(t *testing.T) {
		// No go.mod at the root or any parent: a Go-module requirement on
		// the external path would fail here (report-language-dispatch).
		root := t.TempDir()
		dir, err := resolveReportModuleDir(reportParams{
			analyzerFlag:    "gaze-analyzer-fake",
			analysisRoot:    root,
			analysisRootSet: true,
		})
		if err != nil {
			t.Fatalf("resolveReportModuleDir returned error: %v", err)
		}
		if want := canonicalOf(t, root); dir != want {
			t.Errorf("dir = %q, want the resolved root verbatim %q", dir, want)
		}
	})

	t.Run("language flag alone selects the external branch", func(t *testing.T) {
		root := t.TempDir()
		dir, err := resolveReportModuleDir(reportParams{
			languageFlag:    "python",
			analysisRoot:    root,
			analysisRootSet: true,
		})
		if err != nil {
			t.Fatalf("resolveReportModuleDir returned error: %v", err)
		}
		if want := canonicalOf(t, root); dir != want {
			t.Errorf("dir = %q, want the resolved root verbatim %q", dir, want)
		}
	})

	t.Run("native branch narrows to the module root found from the analysis root", func(t *testing.T) {
		root := newModule(t)
		// The analysis root sits inside the module: the narrowing walks up
		// to the module root exactly as it does from the cwd today.
		sub := filepath.Join(root, "pkg")
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatalf("creating subdirectory: %v", err)
		}
		dir, err := resolveReportModuleDir(reportParams{
			analysisRoot:    sub,
			analysisRootSet: true,
		})
		if err != nil {
			t.Fatalf("resolveReportModuleDir returned error: %v", err)
		}
		if want := canonicalOf(t, root); dir != want {
			t.Errorf("dir = %q, want the module root %q", dir, want)
		}
	})

	t.Run("omitted flag keeps the cwd seed and ignores a leftover value", func(t *testing.T) {
		// analysisRootSet false — the zero value pre-existing test literals
		// carry — so the bogus analysisRoot is ignored and resolution seeds
		// from the working directory, byte-identical to before the flag
		// existed.
		moduleRoot := newModule(t)
		t.Chdir(moduleRoot)
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatalf("getting working directory: %v", err)
		}
		dir, err := resolveReportModuleDir(reportParams{
			analysisRoot: filepath.Join(t.TempDir(), "does-not-exist"),
		})
		if err != nil {
			t.Fatalf("resolveReportModuleDir returned error: %v", err)
		}
		if dir != cwd {
			t.Errorf("dir = %q, want the cwd-derived module root %q", dir, cwd)
		}
	})
}

// TestReportCmd_AnalysisRootThreadsThroughRunE pins the cobra wiring
// task 5.1 added to newReportCmd: the RunE reads
// cmd.Flags().Changed("analysis-root") into reportParams, so a real command
// invocation with a missing --analysis-root fails pre-flight. The
// params-struct tests bypass cobra entirely and would stay green if the
// threading regressed (the TestQualityCmd_AnalysisRootThreadsThroughRunE
// precedent). --format=json keeps the run clear of text mode's unrelated
// --ai pre-flight, which runs before module-dir resolution.
func TestReportCmd_AnalysisRootThreadsThroughRunE(t *testing.T) {
	cmd := newReportCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--format=json", "--analysis-root",
		filepath.Join(t.TempDir(), "missing-root"), "./..."})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected the --analysis-root pre-flight error through cobra, got nil")
	}
	if !strings.Contains(err.Error(), "--analysis-root") {
		t.Errorf("the cobra-wired run must surface the pre-flight failure, got: %v", err)
	}
}
