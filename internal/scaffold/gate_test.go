package scaffold

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// These tests pin the PR gate caller workflow `gaze init --ci` writes
// next to the AI-report workflow (issue #563): one template per CI
// variant, the same test command as that variant's AI-report workflow,
// both coverage sides, a gate job that cannot be silently skipped, and
// the minGateWorkflowTag floor.

// goldenGateVersion is the gaze pin the gate golden files render with.
const goldenGateVersion = "v2.11.0"

// gateVariants lists every gate template with the AI-report template
// whose test command it must share.
var gateVariants = []struct {
	name       string
	ci         ciContext
	aiTemplate string
	golden     string
	analyzer   string
}{
	{"go", ciContext{gazeVersion: goldenGateVersion, goVersion: goldenGoVersion, variant: ciVariantGo},
		ciWorkflowTemplatePath, "golden-gaze-gate.yml", ""},
	{"node", ciContext{gazeVersion: goldenGateVersion, nodeVersion: defaultNodeVersion, variant: ciVariantNode},
		ciWorkflowNodeTemplatePath, "golden-gaze-gate-node.yml", "gaze-analyzer-typescript"},
	{"node-bun", ciContext{gazeVersion: goldenGateVersion, nodeVersion: defaultNodeVersion, variant: ciVariantNode, nodeRunner: nodeRunnerBun},
		ciWorkflowNodeBunTemplatePath, "golden-gaze-gate-node-bun.yml", "gaze-analyzer-typescript"},
	{"node-test", ciContext{gazeVersion: goldenGateVersion, nodeVersion: defaultNodeVersion, variant: ciVariantNode, nodeRunner: nodeRunnerNodeTest},
		ciWorkflowNodeTestTemplatePath, "golden-gaze-gate-node-test.yml", "gaze-analyzer-typescript"},
	{"python", ciContext{gazeVersion: goldenGateVersion, pythonVersion: defaultPythonVersion, variant: ciVariantPython},
		ciWorkflowPythonTemplatePath, "golden-gaze-gate-python.yml", "gaze-analyzer-python"},
}

func renderTemplate(t *testing.T, path string, ci ciContext) []byte {
	t.Helper()
	raw, err := assets.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return renderCIWorkflowTemplateForVariant(raw, ci)
}

func TestRenderGateWorkflow_GoldenFiles(t *testing.T) {
	for _, v := range gateVariants {
		t.Run(v.name, func(t *testing.T) {
			rendered := renderTemplate(t, gateTemplatePath(v.ci), v.ci)
			golden, err := os.ReadFile(filepath.Join("testdata", v.golden))
			if err != nil {
				t.Fatalf("reading golden file: %v", err)
			}
			if !bytes.Equal(rendered, golden) {
				t.Errorf("rendered gate workflow does not match %s.\n--- rendered ---\n%s", v.golden, rendered)
			}
			assertNoPlaceholders(t, string(rendered))
		})
	}
}

type gateTemplateWorkflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Name        string            `yaml:"name"`
		Needs       any               `yaml:"needs"`
		If          string            `yaml:"if"`
		Uses        string            `yaml:"uses"`
		Permissions map[string]string `yaml:"permissions"`
		Strategy    struct {
			Matrix map[string][]string `yaml:"matrix"`
		} `yaml:"strategy"`
		With    map[string]any   `yaml:"with"`
		Secrets map[string]any   `yaml:"secrets"`
		Steps   []map[string]any `yaml:"steps"`
	} `yaml:"jobs"`
}

func parseGateTemplate(t *testing.T, raw []byte) gateTemplateWorkflow {
	t.Helper()
	var wf gateTemplateWorkflow
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatalf("parsing rendered workflow: %v\n%s", err, raw)
	}
	return wf
}

// stepsByName indexes a job's steps by name.
func stepsByName(steps []map[string]any) map[string]map[string]any {
	out := make(map[string]map[string]any, len(steps))
	for _, s := range steps {
		if name, ok := s["name"].(string); ok {
			out[name] = s
		}
	}
	return out
}

func TestRenderGateWorkflow_Structure(t *testing.T) {
	for _, v := range gateVariants {
		t.Run(v.name, func(t *testing.T) {
			wf := parseGateTemplate(t, renderTemplate(t, gateTemplatePath(v.ci), v.ci))
			if _, ok := wf.On["pull_request"]; !ok || len(wf.On) != 1 {
				t.Errorf("on = %v, want pull_request only (the gate needs a base)", wf.On)
			}
			if len(wf.Permissions) != 1 || wf.Permissions["contents"] != "read" {
				t.Errorf("permissions = %v, want contents: read", wf.Permissions)
			}

			test := wf.Jobs["test"]
			if got := test.Strategy.Matrix["side"]; !reflect.DeepEqual(got, []string{"pr", "base"}) {
				t.Errorf("test matrix side = %v, want [pr base]", got)
			}
			steps := stepsByName(test.Steps)
			checkout, _ := steps["Checkout Code"]["with"].(map[string]any)
			if checkout["ref"] != "${{ matrix.side == 'base' && github.event.pull_request.base.sha || '' }}" {
				t.Errorf("checkout ref = %v, want the base SHA on the base side", checkout["ref"])
			}
			upload, _ := steps["Upload coverage"]["with"].(map[string]any)
			if upload["name"] != "coverage-${{ matrix.side }}" || upload["if-no-files-found"] != "error" {
				t.Errorf("upload = %v, want coverage-${{ matrix.side }} failing on no files", upload)
			}

			gate := wf.Jobs["gaze-gate"]
			if gate.Name != "Gaze Gate" || gate.Needs != "test" {
				t.Errorf("gaze-gate name = %q needs = %v, want Gaze Gate needing test", gate.Name, gate.Needs)
			}
			if gate.If != "${{ !cancelled() }}" {
				t.Errorf("gaze-gate if = %q, want ${{ !cancelled() }} so a failed test job fails the gate instead of skipping it", gate.If)
			}
			if want := "unbound-force/gaze/.github/workflows/reusable_gaze_gate.yml@" + goldenGateVersion; gate.Uses != want {
				t.Errorf("gaze-gate uses = %q, want %q", gate.Uses, want)
			}
			if len(gate.Secrets) != 0 {
				t.Errorf("gaze-gate passes secrets %v; the gate needs none", gate.Secrets)
			}
			if gate.With["coverage-artifact"] != "coverage-pr" || gate.With["base-coverage-artifact"] != "coverage-base" ||
				gate.With["gaze-version"] != goldenGateVersion {
				t.Errorf("gaze-gate with = %v", gate.With)
			}
			if got, _ := gate.With["analyzer"].(string); got != v.analyzer {
				t.Errorf("gaze-gate analyzer = %q, want %q", got, v.analyzer)
			}
			for _, limit := range []string{"max-crapload", "max-gaze-crapload", "min-contract-coverage"} {
				if _, set := gate.With[limit]; set {
					t.Errorf("gaze-gate sets the whole-repository limit %s; limits must stay opt-in", limit)
				}
			}
		})
	}
}

// Anti-drift: each gate template's test job runs the same toolchain,
// install, and test steps as its variant's AI-report template, and
// passes the same analyzer inputs, so the two workflows measure the
// same coverage.
func TestRenderGateWorkflow_MatchesAIReportTestCommand(t *testing.T) {
	for _, v := range gateVariants {
		t.Run(v.name, func(t *testing.T) {
			gate := parseGateTemplate(t, renderTemplate(t, gateTemplatePath(v.ci), v.ci))
			ai := parseGateTemplate(t, renderTemplate(t, v.aiTemplate, v.ci))
			gateSteps, aiSteps := stepsByName(gate.Jobs["test"].Steps), stepsByName(ai.Jobs["test"].Steps)
			if len(gateSteps) != len(aiSteps) {
				t.Errorf("gate test job has %d steps, AI report %d", len(gateSteps), len(aiSteps))
			}
			for name, aiStep := range aiSteps {
				if name == "Checkout Code" || name == "Upload coverage" {
					continue
				}
				if !reflect.DeepEqual(gateSteps[name], aiStep) {
					t.Errorf("step %q differs:\n gate: %v\n   ai: %v", name, gateSteps[name], aiStep)
				}
			}
			for _, input := range []string{"analyzer", "packages", "setup", "node-version", "python-version"} {
				if gate.Jobs["gaze-gate"].With[input] != ai.Jobs["gaze-ai-report"].With[input] {
					t.Errorf("input %s = %v, AI report %v", input,
						gate.Jobs["gaze-gate"].With[input], ai.Jobs["gaze-ai-report"].With[input])
				}
			}
		})
	}
}

func TestGateTemplatePath_EveryVariant(t *testing.T) {
	for _, v := range gateVariants {
		want := "assets/ci/" + strings.TrimPrefix(v.golden, "golden-")
		if got := gateTemplatePath(v.ci); got != want {
			t.Errorf("%s: gateTemplatePath = %q, want %q", v.name, got, want)
		}
	}
}

func gateDiskPath(dir string) string {
	return filepath.Join(dir, filepath.FromSlash(gateWorkflowPath))
}

func TestRun_CI_EmitsGateNextToAIReport(t *testing.T) {
	dir := t.TempDir()
	writeGoMod(t, dir, "go 1.24")
	var buf bytes.Buffer
	result, err := Run(Options{TargetDir: dir, Version: goldenGateVersion, CI: true, Stdout: &buf})
	if err != nil {
		t.Fatalf("Run() returned error: %v", err)
	}
	if !containsString(result.Created, ciWorkflowPath) || !containsString(result.Created, gateWorkflowPath) {
		t.Fatalf("Created = %v, want both %s and %s", result.Created, ciWorkflowPath, gateWorkflowPath)
	}
	got, err := os.ReadFile(gateDiskPath(dir))
	if err != nil {
		t.Fatalf("reading gate workflow: %v", err)
	}
	want := renderTemplate(t, gateWorkflowTemplatePath, ciContext{gazeVersion: goldenGateVersion, goVersion: "1.24", variant: ciVariantGo})
	if !bytes.Equal(got, want) {
		t.Errorf("gate workflow on disk does not match the rendered Go template:\n%s", got)
	}
	out := buf.String()
	for _, line := range []string{"created: " + gateWorkflowPath, "CI next steps for " + gateWorkflowPath, `"Gaze Gate / Gaze Gate"`} {
		if !strings.Contains(out, line) {
			t.Errorf("output missing %q:\n%s", line, out)
		}
	}
}

func TestRun_CI_GateForEveryVariant(t *testing.T) {
	markers := map[string]map[string]string{
		"node":      {"package.json": `{"scripts": {"test": "vitest"}}`},
		"node-bun":  {"package.json": `{}`, "bun.lockb": ""},
		"node-test": {"package.json": `{"scripts": {"test": "node --test"}}`},
		"python":    {"pyproject.toml": "[project]\nname = \"x\"\n"},
	}
	for name, files := range markers {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for rel, content := range files {
				if err := os.WriteFile(filepath.Join(dir, rel), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Run(Options{TargetDir: dir, Version: goldenGateVersion, CI: true, Stdout: &bytes.Buffer{}}); err != nil {
				t.Fatalf("Run() returned error: %v", err)
			}
			got, err := os.ReadFile(gateDiskPath(dir))
			if err != nil {
				t.Fatalf("reading gate workflow: %v", err)
			}
			for _, v := range gateVariants {
				if v.name == name {
					golden, err := os.ReadFile(filepath.Join("testdata", v.golden))
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(got, golden) {
						t.Errorf("%s gate workflow does not match %s:\n%s", name, v.golden, got)
					}
					return
				}
			}
			t.Fatalf("no gate variant named %s", name)
		})
	}
}

// A pin below minGateWorkflowTag still scaffolds the AI report and
// skips only the gate, naming the floor.
func TestRun_CI_GateSkippedBelowFloor(t *testing.T) {
	dir := t.TempDir()
	writeGoMod(t, dir, "go 1.24")
	var buf bytes.Buffer
	result, err := Run(Options{TargetDir: dir, Version: "v2.10.0", CI: true, Stdout: &buf})
	if err != nil {
		t.Fatalf("Run() returned error: %v", err)
	}
	if !containsString(result.Created, ciWorkflowPath) {
		t.Errorf("AI-report workflow not created below the gate floor: %v", result.Created)
	}
	if containsString(result.Created, gateWorkflowPath) {
		t.Errorf("gate workflow created for a pin below %s", minGateWorkflowTag)
	}
	if _, err := os.Stat(gateDiskPath(dir)); !os.IsNotExist(err) {
		t.Errorf("gate workflow exists on disk for a pin below the floor: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "first ships in "+minGateWorkflowTag) {
		t.Errorf("output does not name the gate floor:\n%s", out)
	}
	if strings.Contains(out, "CI next steps for "+gateWorkflowPath) {
		t.Errorf("gate next steps printed for a workflow that was not written:\n%s", out)
	}
}

func TestRun_CI_GateSkipIfPresentAndForce(t *testing.T) {
	dir := t.TempDir()
	writeGoMod(t, dir, "go 1.24")
	if _, err := Run(Options{TargetDir: dir, Version: goldenGateVersion, CI: true, Stdout: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	edited := []byte("# my gate\n")
	if err := os.WriteFile(gateDiskPath(dir), edited, 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Run(Options{TargetDir: dir, Version: goldenGateVersion, CI: true, Stdout: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(gateDiskPath(dir)); !bytes.Equal(got, edited) || !containsString(result.Skipped, gateWorkflowPath) {
		t.Errorf("rerun without --force touched the user-owned gate (skipped = %v)", result.Skipped)
	}
	result, err = Run(Options{TargetDir: dir, Version: goldenGateVersion, CI: true, Force: true, Stdout: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(gateDiskPath(dir)); bytes.Equal(got, edited) || !containsString(result.Overwritten, gateWorkflowPath) {
		t.Errorf("--force did not regenerate the gate (overwritten = %v)", result.Overwritten)
	}
}
