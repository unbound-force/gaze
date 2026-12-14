package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Cross-file parity guard for the Go toolchain floor: the scaffold
// fallback constant and the two workflow files that hand-mirror it.
// Nothing links them at build time, so this test is what fails when a
// Go-version bump updates one or two of them but not all three.

// reusableGoVersionDefault extracts the workflow_call go-version input's
// default from .github/workflows/reusable_gaze_ai_report.yml. Tests run
// with the package directory as the working directory, so the repo root
// is two levels up.
func reusableGoVersionDefault(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "reusable_gaze_ai_report.yml"))
	if err != nil {
		t.Fatalf("reading reusable_gaze_ai_report.yml: %v", err)
	}
	var wf struct {
		On struct {
			WorkflowCall struct {
				Inputs struct {
					GoVersion struct {
						Default string `yaml:"default"`
					} `yaml:"go-version"`
				} `yaml:"inputs"`
			} `yaml:"workflow_call"`
		} `yaml:"on"`
	}
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatalf("parsing reusable_gaze_ai_report.yml: %v", err)
	}
	if v := wf.On.WorkflowCall.Inputs.GoVersion.Default; v != "" {
		return v
	}
	t.Fatalf("reusable_gaze_ai_report.yml has no on.workflow_call.inputs.go-version.default — update this extraction")
	return ""
}

// canarySetupGoVersion extracts the go-version pinned by the install
// canary's actions/setup-go step in .github/workflows/install-canary.yml.
func canarySetupGoVersion(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "install-canary.yml"))
	if err != nil {
		t.Fatalf("reading install-canary.yml: %v", err)
	}
	var wf struct {
		Jobs map[string]struct {
			Steps []struct {
				Uses string `yaml:"uses"`
				With struct {
					GoVersion string `yaml:"go-version"`
				} `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatalf("parsing install-canary.yml: %v", err)
	}
	// Primary: the step whose `uses` pins actions/setup-go.
	for _, job := range wf.Jobs {
		for _, step := range job.Steps {
			if strings.Contains(step.Uses, "actions/setup-go") {
				if step.With.GoVersion == "" {
					t.Fatalf("install-canary.yml: actions/setup-go step has no with.go-version — update this extraction")
				}
				return step.With.GoVersion
			}
		}
	}
	// Fallback for a changed step structure: any step's with.go-version.
	for _, job := range wf.Jobs {
		for _, step := range job.Steps {
			if step.With.GoVersion != "" {
				return step.With.GoVersion
			}
		}
	}
	t.Fatalf("install-canary.yml has no actions/setup-go step (or any with.go-version) — update this extraction")
	return ""
}

// TestGoVersionParity_ScaffoldWorkflowCanary fails when any of the three
// hand-synced Go toolchain values drifts apart: the scaffold fallback
// constant (defaultGoVersion), the reusable workflow's workflow_call
// go-version input default, and the install canary's setup-go pin.
func TestGoVersionParity_ScaffoldWorkflowCanary(t *testing.T) {
	// Design D5: these three values must stay equal; this test is the guard.

	sources := []struct {
		name  string
		value string
	}{
		{"internal/scaffold/scaffold.go defaultGoVersion", defaultGoVersion},
		{".github/workflows/reusable_gaze_ai_report.yml inputs.go-version.default", reusableGoVersionDefault(t)},
		{".github/workflows/install-canary.yml actions/setup-go with.go-version", canarySetupGoVersion(t)},
	}
	for _, s := range sources {
		if s.value != sources[0].value {
			t.Errorf("%s = %q, want %q — the three Go toolchain values are hand-synced; bump all three together", s.name, s.value, sources[0].value)
		}
	}
}
