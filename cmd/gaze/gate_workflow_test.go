package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// These tests pin the reusable PR gate workflow (issue #563,
// .github/workflows/reusable_gaze_gate.yml): its no-secret contract,
// and — by executing its real run scripts — the package selection, the
// fail-closed measurement checks, and the verdict it reports.

const gateWorkflowFile = "reusable_gaze_gate.yml"

// gateWorkflow decodes the reusable gate's workflow_call surface.
type gateWorkflow struct {
	On struct {
		WorkflowCall struct {
			Inputs  map[string]reusableInput `yaml:"inputs"`
			Secrets map[string]any           `yaml:"secrets"`
		} `yaml:"workflow_call"`
	} `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]ciJob  `yaml:"jobs"`
}

func loadGateWorkflow(t *testing.T) gateWorkflow {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", gateWorkflowFile))
	if err != nil {
		t.Fatalf("read %s: %v", gateWorkflowFile, err)
	}
	var wf gateWorkflow
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatalf("parse %s: %v", gateWorkflowFile, err)
	}
	return wf
}

func gateStep(t *testing.T, wf gateWorkflow, name string) ciStep {
	t.Helper()
	job, ok := wf.Jobs["gaze-gate"]
	if !ok {
		t.Fatal("gate workflow must contain the gaze-gate job")
	}
	for _, step := range job.Steps {
		if step.Name == name {
			return step
		}
	}
	t.Fatalf("gaze-gate job must contain a step named %q", name)
	return ciStep{}
}

// The gate needs no secrets, takes both coverage artifacts, keeps the
// whole-repository limits optional and unset, and carries the AI
// report's external-analyzer inputs.
func TestGateWorkflow_Contract(t *testing.T) {
	wf := loadGateWorkflow(t)
	if len(wf.On.WorkflowCall.Secrets) != 0 {
		t.Errorf("gate declares secrets %v; it must need none", wf.On.WorkflowCall.Secrets)
	}
	if len(wf.Permissions) != 1 || wf.Permissions["contents"] != "read" {
		t.Errorf("workflow permissions = %v, want exactly contents: read", wf.Permissions)
	}
	job := wf.Jobs["gaze-gate"]
	if len(job.Permissions) != 1 || job.Permissions["contents"] != "read" {
		t.Errorf("gaze-gate permissions = %v, want exactly contents: read", job.Permissions)
	}
	inputs := wf.On.WorkflowCall.Inputs
	for _, name := range []string{"coverage-artifact", "base-coverage-artifact"} {
		if in, ok := inputs[name]; !ok || !in.Required || in.Type != "string" {
			t.Errorf("input %s = %+v, want a required string", name, in)
		}
	}
	for _, name := range []string{"max-crapload", "max-gaze-crapload", "min-contract-coverage"} {
		in, ok := inputs[name]
		if !ok || in.Required || in.Type != "number" || in.Default != -1 {
			t.Errorf("input %s = %+v, want an optional number defaulting to -1 (unset)", name, in)
		}
	}
	ai := loadReusableWorkflow(t).On.WorkflowCall.Inputs
	for _, name := range []string{"analyzer", "language", "packages", "setup", "node-version", "python-version", "go-version", "coverprofile", "build-from-source"} {
		in, ok := inputs[name]
		if !ok {
			t.Errorf("gate is missing the %s input the AI report has", name)
			continue
		}
		if in.Type != ai[name].Type || in.Default != ai[name].Default {
			t.Errorf("input %s = %+v, want the AI report's type and default %+v", name, in, ai[name])
		}
	}
	if in := inputs["changed-packages-only"]; in.Type != "boolean" || in.Default != true {
		t.Errorf("changed-packages-only = %+v, want a boolean defaulting to true", in)
	}
	for _, step := range job.Steps {
		for _, v := range step.Env {
			if strings.Contains(v, "secrets.") {
				t.Errorf("step %q reads a secret: %s", step.Name, v)
			}
		}
	}
	run := gateStep(t, wf, "Run gaze gate").Run
	for _, want := range []string{"--baseline-regressions=over-threshold", `--baseline="$out/base.json"`, `--baseline-root="$BASE_DIR"`} {
		if !strings.Contains(run, want) {
			t.Errorf("Run gaze gate script does not pass %s", want)
		}
	}
	limits := gateStep(t, wf, "Check whole-repository limits")
	if !strings.Contains(limits.If, "inputs.max-crapload >= 0") || !strings.Contains(limits.If, "inputs.min-contract-coverage >= 0") {
		t.Errorf("whole-repository limits step if = %q, want it to run only when a limit is set", limits.If)
	}
}

// requireTools skips when a tool the workflow scripts use is missing.
func requireTools(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("skipping: %s not found in PATH", tool)
		}
	}
}

// gitRun runs git in dir with a fixed identity.
func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// writeTree writes files (path -> content) under dir.
func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// gateRepo creates a git repository holding a small Go module, commits
// base, then applies head on top and commits it. It returns the
// repository dir, a worktree of the base commit, and the base SHA.
func gateRepo(t *testing.T, base, head map[string]string, removed ...string) (repo, baseDir, baseSHA string) {
	t.Helper()
	repo = t.TempDir()
	gitRun(t, repo, "init", "-q")
	writeTree(t, repo, base)
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "-m", "base")
	baseSHA = gitRun(t, repo, "rev-parse", "HEAD")
	writeTree(t, repo, head)
	for _, rel := range removed {
		if err := os.RemoveAll(filepath.Join(repo, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-q", "--allow-empty", "-m", "head")
	baseDir = filepath.Join(t.TempDir(), "base")
	gitRun(t, repo, "worktree", "add", "-q", "--detach", baseDir, baseSHA)
	return repo, baseDir, baseSHA
}

// runGateStep runs a gate workflow step's script in dir with env and
// returns its outputs, step summary, combined output, and error.
func runGateStep(t *testing.T, step ciStep, dir string, env map[string]string) (outputs map[string]string, summary, output string, err error) {
	t.Helper()
	tmp := t.TempDir()
	outFile := filepath.Join(tmp, "output")
	summaryFile := filepath.Join(tmp, "summary")
	cmd := exec.Command("bash", "-c", step.Run)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GITHUB_OUTPUT="+outFile, "GITHUB_STEP_SUMMARY="+summaryFile, "RUNNER_TEMP="+tmp)
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.CombinedOutput()
	outputs = map[string]string{}
	if raw, readErr := os.ReadFile(outFile); readErr == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				outputs[k] = v
			}
		}
	}
	rawSummary, _ := os.ReadFile(summaryFile)
	return outputs, string(rawSummary), string(out), err
}

const gateGoMod = "module example.com/m\n\ngo 1.21\n"

func gateBaseTree() map[string]string {
	return map[string]string{
		"go.mod":                     gateGoMod,
		"a/a.go":                     "package a\n\nfunc A() int { return 1 }\n",
		"b/b.go":                     "package b\n\nfunc B() int { return 2 }\n",
		"a/testdata/fixture.txt":     "x\n",
		"docs/guide.md":              "# guide\n",
		"internal/c/c.go":            "package c\n\nfunc C() int { return 3 }\n",
		"internal/c/testdata/x/x.go": "package x\n",
	}
}

func TestGateWorkflow_SelectPackages(t *testing.T) {
	requireTools(t, "bash", "git", "go")
	step := gateStep(t, loadGateWorkflow(t), "Select packages")
	tests := []struct {
		name               string
		head               map[string]string
		removed            []string
		env                map[string]string
		wantHead, wantBase string
		wantNarrowed       string
	}{
		{
			name:     "a changed package is scored on both sides",
			head:     map[string]string{"a/a.go": "package a\n\nfunc A() int { return 10 }\n"},
			wantHead: "./a", wantBase: "./a", wantNarrowed: "true",
		},
		{
			name:     "test data counts for the package that reads it",
			head:     map[string]string{"internal/c/testdata/x/x.go": "package x\n\nvar V = 1\n"},
			wantHead: "./internal/c", wantBase: "./internal/c", wantNarrowed: "true",
		},
		{
			name:     "a new package is scored at the PR only",
			head:     map[string]string{"d/d.go": "package d\n\nfunc D() int { return 4 }\n", "b/b.go": "package b\n\nfunc B() int { return 20 }\n"},
			wantHead: "./b ./d", wantBase: "./b", wantNarrowed: "true",
		},
		{
			name:     "a removed package is scored at the base only",
			removed:  []string{"b"},
			wantHead: "", wantBase: "./b", wantNarrowed: "true",
		},
		{
			name:     "a go.mod change scores the full pattern",
			head:     map[string]string{"go.mod": gateGoMod + "\n// comment\n", "a/a.go": "package a\n\nfunc A() int { return 10 }\n"},
			wantHead: "./...", wantBase: "./...", wantNarrowed: "false",
		},
		{
			name:     "a gaze config change scores the full pattern",
			head:     map[string]string{".gaze.yaml": "exclude: []\n"},
			wantHead: "./...", wantBase: "./...", wantNarrowed: "false",
		},
		{
			name:     "a change outside every package scores the full pattern",
			head:     map[string]string{"docs/guide.md": "# guide v2\n"},
			wantHead: "./...", wantBase: "./...", wantNarrowed: "false",
		},
		{
			name:     "changed-packages-only off scores the full pattern",
			head:     map[string]string{"a/a.go": "package a\n\nfunc A() int { return 10 }\n"},
			env:      map[string]string{"CHANGED_ONLY": "false"},
			wantHead: "./...", wantBase: "./...", wantNarrowed: "false",
		},
		{
			name:     "an external analyzer scores the full pattern",
			head:     map[string]string{"a/a.go": "package a\n\nfunc A() int { return 10 }\n"},
			env:      map[string]string{"ANALYZER": "gaze-analyzer-python", "PACKAGES": "./src/..."},
			wantHead: "./src/...", wantBase: "./src/...", wantNarrowed: "false",
		},
		{
			name:     "the packages pattern bounds the selection",
			head:     map[string]string{"a/a.go": "package a\n\nfunc A() int { return 10 }\n", "internal/c/c.go": "package c\n\nfunc C() int { return 30 }\n"},
			env:      map[string]string{"PACKAGES": "./internal/..."},
			wantHead: "./internal/c", wantBase: "./internal/c", wantNarrowed: "true",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, baseDir, baseSHA := gateRepo(t, gateBaseTree(), tt.head, tt.removed...)
			env := map[string]string{
				"ANALYZER": "", "LANGUAGE": "", "PACKAGES": "./...", "CHANGED_ONLY": "true",
				"BASE_SHA": baseSHA, "BASE_DIR": baseDir, "GOFLAGS": "-mod=mod",
			}
			for k, v := range tt.env {
				env[k] = v
			}
			outputs, _, output, err := runGateStep(t, step, repo, env)
			if err != nil {
				t.Fatalf("Select packages failed: %v\n%s", err, output)
			}
			if outputs["head"] != tt.wantHead || outputs["base"] != tt.wantBase || outputs["narrowed"] != tt.wantNarrowed {
				t.Errorf("outputs = head %q base %q narrowed %q; want head %q base %q narrowed %q\n%s",
					outputs["head"], outputs["base"], outputs["narrowed"],
					tt.wantHead, tt.wantBase, tt.wantNarrowed, output)
			}
		})
	}
}

// stubGaze installs a `gaze` stub that answers the base run (no
// --baseline) and the head run (--baseline) with canned output and
// exit codes, logging each call's arguments.
func stubGaze(t *testing.T) (binDir, logFile string) {
	t.Helper()
	binDir = t.TempDir()
	logFile = filepath.Join(binDir, "calls")
	script := `#!/usr/bin/env bash
side=base
for arg in "$@"; do case "$arg" in --baseline=*) side=head ;; esac; done
echo "$side $*" >> "$GAZE_LOG"
if [ "$side" = base ]; then
  [ -z "${GAZE_BASE_JSON:-}" ] || cat "$GAZE_BASE_JSON"
  exit "${GAZE_BASE_EXIT:-0}"
fi
[ -z "${GAZE_HEAD_JSON:-}" ] || cat "$GAZE_HEAD_JSON"
exit "${GAZE_HEAD_EXIT:-0}"
`
	if err := os.WriteFile(filepath.Join(binDir, "gaze"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return binDir, logFile
}

const (
	stubBaseReport = `{"scores": [{"function": "A", "file": "a/a.go", "line": 3, "crap": 1}], "summary": {}}`
	stubHeadPass   = `{"scores": [{"function": "A", "file": "a/a.go", "line": 3, "crap": 1, "status": "unchanged"}],
		"new_functions": [], "removed_functions": [],
		"comparison": {"regressions": 0, "improvements": 0, "new_functions": 0, "new_violations": 0, "removed_functions": 0,
			"unchanged": 1, "new_function_threshold": 30, "new_function_gaze_crap_threshold": 30,
			"regression_scope": "over-threshold", "regression_violations": 0, "passed": true}, "summary": {}}`
	stubHeadFail = `{"scores": [{"function": "A", "file": "a/a.go", "line": 3, "crap": 42, "baseline_crap": 6, "status": "regression", "violation": true}],
		"new_functions": [{"function": "New|Pipe", "file": "a/n.go", "line": 9, "crap": 72, "status": "new_violation"},
			{"function": "Fine", "file": "a/f.go", "line": 1, "crap": 1, "status": "new"}],
		"removed_functions": [],
		"comparison": {"regressions": 1, "improvements": 0, "new_functions": 1, "new_violations": 1, "removed_functions": 0,
			"unchanged": 0, "new_function_threshold": 30, "new_function_gaze_crap_threshold": 30,
			"regression_scope": "over-threshold", "regression_violations": 1, "passed": false}, "summary": {}}`
)

func TestGateWorkflow_RunGate(t *testing.T) {
	requireTools(t, "bash", "jq")
	step := gateStep(t, loadGateWorkflow(t), "Run gaze gate")
	profile := "mode: set\nexample.com/m/a/a.go:3.16,3.26 1 1\n"

	tests := []struct {
		name           string
		headProfile    *string
		baseProfile    *string
		env            map[string]string
		baseJSON       string
		headJSON       string
		wantPass       bool
		wantSummary    []string
		wantCalls      []string
		wantNoHeadCall bool
	}{
		{
			name: "an unchanged PR passes", baseJSON: stubBaseReport, headJSON: stubHeadPass,
			env:         map[string]string{"GAZE_HEAD_EXIT": "0"},
			wantPass:    true,
			wantSummary: []string{"Gaze Gate: PASS", "0 new over threshold, 0 made worse over threshold"},
		},
		{
			name: "a failing comparison fails and lists the functions", baseJSON: stubBaseReport, headJSON: stubHeadFail,
			env: map[string]string{"GAZE_HEAD_EXIT": "1"},
			wantSummary: []string{"Gaze Gate: FAIL", "`New\\|Pipe`", "new function over threshold",
				"`A`", "6 → 42", "made worse, now over threshold"},
		},
		{
			name: "a missing PR coverprofile cannot measure", headProfile: ptr(""), baseJSON: stubBaseReport, headJSON: stubHeadPass,
			wantSummary: []string{"cannot measure", "PR coverprofile 'coverage.out' is missing or empty"},
		},
		{
			name: "a base coverprofile without blocks cannot measure", baseProfile: ptr("mode: set\n"), baseJSON: stubBaseReport, headJSON: stubHeadPass,
			wantSummary: []string{"cannot measure", "base coverprofile 'coverage.out' holds no coverage blocks"},
		},
		{
			name: "a base gaze cannot analyze cannot measure", baseJSON: stubBaseReport, headJSON: stubHeadPass,
			env:         map[string]string{"GAZE_BASE_EXIT": "1"},
			wantSummary: []string{"cannot measure", "gaze could not analyze the base commit"},
		},
		{
			name: "a PR gaze that writes no report cannot measure", baseJSON: stubBaseReport, headJSON: "",
			env:         map[string]string{"GAZE_HEAD_EXIT": "1"},
			wantSummary: []string{"cannot measure", "gaze could not analyze the pull request (exit 1)"},
		},
		{
			name: "a full run with no base functions cannot measure", baseJSON: `{"scores": [], "summary": {}}`, headJSON: stubHeadPass,
			env:         map[string]string{"NARROWED": "false", "HEAD_PATTERNS": "./...", "BASE_PATTERNS": "./..."},
			wantSummary: []string{"cannot measure", "gaze scored no functions at the base commit"},
		},
		{
			name: "a narrowed run with no functions falls back to the full pattern", baseJSON: `{"scores": [], "summary": {}}`, headJSON: stubHeadPass,
			wantSummary: []string{"cannot measure", "gaze scored no functions at the base commit"},
			wantCalls:   []string{"base crap ./a ", "base crap ./... "},
		},
		{
			name: "contract coverage degraded everywhere cannot measure", baseJSON: `{"scores": [{"function": "A"}], "summary": {"ssa_all_degraded": true}}`, headJSON: stubHeadPass,
			wantSummary: []string{"cannot measure", "SSA degraded everywhere"},
		},
		{
			name:     "an analyzer that found no coverage data cannot measure",
			baseJSON: `{"scores": [{"function": "A", "line_coverage": 0}, {"function": "B", "line_coverage": 0}], "summary": {}}`, headJSON: stubHeadPass,
			env:         map[string]string{"ANALYZER": "gaze-analyzer-typescript", "NARROWED": "false", "HEAD_PATTERNS": "./src/...", "BASE_PATTERNS": "./src/..."},
			wantSummary: []string{"cannot measure", "no function has any line coverage at the base side"},
		},
		{
			name:        "an analyzer run with coverage passes without a coverprofile",
			headProfile: ptr(""), baseProfile: ptr(""),
			baseJSON: `{"scores": [{"function": "A", "line_coverage": 50}], "summary": {}}`, headJSON: stubHeadPass,
			env:      map[string]string{"ANALYZER": "gaze-analyzer-typescript", "NARROWED": "false", "HEAD_PATTERNS": "./src/...", "BASE_PATTERNS": "./src/..."},
			wantPass: true, wantSummary: []string{"Gaze Gate: PASS", "the full package pattern"},
			wantCalls: []string{"base crap ./src/... --format=json --analyzer=gaze-analyzer-typescript"},
		},
		{
			name: "a passing comparison with a non-zero exit cannot measure", baseJSON: stubBaseReport, headJSON: stubHeadPass,
			env:         map[string]string{"GAZE_HEAD_EXIT": "2"},
			wantSummary: []string{"cannot measure", "gaze exited 2 after a passing comparison"},
		},
		{
			name: "an all-new package set compares against an empty base", baseJSON: "", headJSON: stubHeadPass,
			env:      map[string]string{"BASE_PATTERNS": "", "HEAD_PATTERNS": "./d"},
			wantPass: true, wantSummary: []string{"Gaze Gate: PASS"},
			wantCalls: []string{"head crap ./d "},
		},
		{
			name: "removing every touched package passes with nothing to judge", baseJSON: stubBaseReport, headJSON: "",
			env:      map[string]string{"HEAD_PATTERNS": ""},
			wantPass: true, wantSummary: []string{"Gaze Gate: PASS", "nothing to judge"},
			wantNoHeadCall: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			head, base := t.TempDir(), t.TempDir()
			for dir, p := range map[string]*string{head: tt.headProfile, base: tt.baseProfile} {
				content := profile
				if p != nil {
					content = *p
				}
				if content != "" {
					writeTree(t, dir, map[string]string{"coverage.out": content})
				}
			}
			binDir, logFile := stubGaze(t)
			fixtures := t.TempDir()
			env := map[string]string{
				"PATH":     binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
				"GAZE_LOG": logFile, "ANALYZER": "", "LANGUAGE": "", "PACKAGES": "./...",
				"COVERPROFILE": "coverage.out", "BASE_SHA": "abc123", "BASE_DIR": base,
				"HEAD_PATTERNS": "./a", "BASE_PATTERNS": "./a", "NARROWED": "true",
			}
			if tt.baseJSON != "" {
				env["GAZE_BASE_JSON"] = filepath.Join(fixtures, "base.json")
				writeTree(t, fixtures, map[string]string{"base.json": tt.baseJSON})
			}
			if tt.headJSON != "" {
				env["GAZE_HEAD_JSON"] = filepath.Join(fixtures, "head.json")
				writeTree(t, fixtures, map[string]string{"head.json": tt.headJSON})
			}
			for k, v := range tt.env {
				env[k] = v
			}
			_, summary, output, err := runGateStep(t, step, head, env)
			if tt.wantPass && err != nil {
				t.Fatalf("gate failed, want pass: %v\n%s\nsummary:\n%s", err, output, summary)
			}
			if !tt.wantPass && err == nil {
				t.Fatalf("gate passed, want failure\n%s\nsummary:\n%s", output, summary)
			}
			for _, want := range tt.wantSummary {
				if !strings.Contains(summary, want) {
					t.Errorf("summary missing %q:\n%s\noutput:\n%s", want, summary, output)
				}
			}
			calls, _ := os.ReadFile(logFile)
			for _, want := range tt.wantCalls {
				if !strings.Contains(string(calls), want) {
					t.Errorf("gaze calls missing %q:\n%s", want, calls)
				}
			}
			if tt.wantNoHeadCall && strings.Contains(string(calls), "head ") {
				t.Errorf("gaze ran at the PR with no packages to score:\n%s", calls)
			}
		})
	}
}

func ptr(s string) *string { return &s }

// complexBody is a function body with cyclomatic complexity 9.
const complexBody = `
	n := 0
	if x > 1 { n++ }
	if x > 2 { n++ }
	if x > 3 { n++ }
	if x > 4 { n++ }
	if x > 5 { n++ }
	if x > 6 { n++ }
	if x > 7 { n++ }
	if x > 8 { n++ }
	return n
`

// TestGateWorkflow_EndToEnd runs the gate's real scripts with a real
// gaze build against real coverage at a base and a PR commit, covering
// the issue's acceptance scenarios end to end.
func TestGateWorkflow_EndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping: builds gaze and runs go test in temporary modules")
	}
	requireTools(t, "bash", "git", "go", "jq")
	wf := loadGateWorkflow(t)
	selectStep, runStep := gateStep(t, wf, "Select packages"), gateStep(t, wf, "Run gaze gate")

	binDir := t.TempDir()
	build := exec.Command("go", "build", "-o", filepath.Join(binDir, "gaze"), ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building gaze: %v\n%s", err, out)
	}

	covered := "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Fatal(\"A\")\n\t}\n}\n"
	coversParse := "package a\n\nimport \"testing\"\n\nfunc TestParse(t *testing.T) {\n\tfor x := 0; x < 10; x++ {\n\t\tif Parse(x) < 0 {\n\t\t\tt.Fatal(x)\n\t\t}\n\t}\n}\n"
	base := map[string]string{
		"go.mod":          gateGoMod,
		"a/a.go":          "package a\n\nfunc A() int { return 1 }\n\nfunc Parse(x int) int {" + complexBody + "}\n",
		"a/a_test.go":     covered,
		"a/parse_test.go": coversParse,
		"b/b.go":          "package b\n\n// Bad is complex and untested.\nfunc Bad(x int) int {" + complexBody + "}\n",
	}
	tests := []struct {
		name        string
		head        map[string]string
		removed     []string
		wantPass    bool
		wantSummary []string
	}{
		{
			name:        "a PR adding an untested complex function fails",
			head:        map[string]string{"a/new.go": "package a\n\nfunc Added(x int) int {" + complexBody + "}\n"},
			wantSummary: []string{"Gaze Gate: FAIL", "`Added`", "new function over threshold"},
		},
		{
			name:        "a PR making a tested function untested fails",
			removed:     []string{"a/parse_test.go"},
			wantSummary: []string{"Gaze Gate: FAIL", "`Parse`", "made worse, now over threshold"},
		},
		{
			name:        "a PR touching an already-bad function without making it worse passes",
			head:        map[string]string{"b/b.go": "package b\n\n// Bad is complex, untested, and documented.\nfunc Bad(x int) int {" + complexBody + "}\n"},
			wantPass:    true,
			wantSummary: []string{"Gaze Gate: PASS", "Compared the packages the pull request touched"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, baseDir, baseSHA := gateRepo(t, base, tt.head, tt.removed...)
			for _, dir := range []string{repo, baseDir} {
				cmd := exec.Command("go", "test", "-count=1", "-coverprofile=coverage.out", "./...")
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("go test in %s: %v\n%s", dir, err, out)
				}
			}
			env := map[string]string{
				"PATH":     binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
				"ANALYZER": "", "LANGUAGE": "", "PACKAGES": "./...", "CHANGED_ONLY": "true",
				"COVERPROFILE": "coverage.out", "BASE_SHA": baseSHA, "BASE_DIR": baseDir,
				"GOFLAGS": "-mod=mod",
			}
			outputs, _, output, err := runGateStep(t, selectStep, repo, env)
			if err != nil {
				t.Fatalf("Select packages failed: %v\n%s", err, output)
			}
			env["HEAD_PATTERNS"], env["BASE_PATTERNS"], env["NARROWED"] = outputs["head"], outputs["base"], outputs["narrowed"]
			_, summary, output, err := runGateStep(t, runStep, repo, env)
			t.Logf("step summary:\n%s", summary)
			if tt.wantPass && err != nil {
				t.Fatalf("gate failed, want pass: %v\n%s\nsummary:\n%s", err, output, summary)
			}
			if !tt.wantPass && err == nil {
				t.Fatalf("gate passed, want failure\n%s\nsummary:\n%s", output, summary)
			}
			for _, want := range tt.wantSummary {
				if !strings.Contains(summary, want) {
					t.Errorf("summary missing %q:\n%s\noutput:\n%s", want, summary, output)
				}
			}
		})
	}
}

// The release pipeline checks the gate's gaze-version default against
// the tag, as it does the AI report's: callers pinned to @vX.Y.Z that
// omit gaze-version install the release the tagged file names.
func TestGateWorkflow_ReleaseValidatesDefault(t *testing.T) {
	job, ok := loadCIWorkflow(t, "release.yml").Jobs["validate-ai-report-default"]
	if !ok {
		t.Fatal("release.yml must contain the validate-ai-report-default job")
	}
	want := `.github/scripts/validate-ai-report-default.sh -- "$RELEASE_TAG" .github/workflows/` + gateWorkflowFile
	for _, step := range job.Steps {
		if strings.TrimSpace(step.Run) == want {
			return
		}
	}
	t.Errorf("validate-ai-report-default has no step running %q", want)
}
