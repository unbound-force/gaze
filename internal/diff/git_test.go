package diff

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitDiffer_GitNotFound(t *testing.T) {
	// Deterministically remove git from PATH so exec.LookPath fails
	// regardless of the host environment.
	t.Setenv("PATH", t.TempDir())
	_, err := (&GitDiffer{}).Diff("HEAD")
	if err == nil || !strings.Contains(err.Error(), "git binary not found: --gate-on-change requires git") {
		t.Fatalf("got err %v, want 'git binary not found: --gate-on-change requires git'", err)
	}
}

func TestGitDiffer_InvalidRef(t *testing.T) {
	gd := &GitDiffer{}
	_, err := gd.Diff("nonexistent-branch-xyz-12345")
	if err == nil {
		t.Skip("git ref unexpectedly resolved")
	}
	if !strings.Contains(err.Error(), "git diff failed") {
		t.Errorf("error = %q, want it to contain %q", err.Error(), "git diff failed")
	}
}

func TestDiffArgs(t *testing.T) {
	tests := []struct {
		name string
		ref  string
		want []string
	}{
		{
			name: "staged",
			ref:  "staged",
			want: []string{"-c", "core.quotepath=false", "diff", "--staged", "--unified=0", "--no-ext-diff", "--no-color"},
		},
		{
			name: "ref",
			ref:  "HEAD",
			want: []string{"-c", "core.quotepath=false", "diff", "HEAD", "--unified=0", "--no-ext-diff", "--no-color"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := diffArgs(tt.ref)
			if len(got) != len(tt.want) {
				t.Fatalf("diffArgs(%q) = %v, want %v", tt.ref, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("diffArgs(%q)[%d] = %q, want %q", tt.ref, i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestGitDiffer_RejectsLeadingDashRef(t *testing.T) {
	gd := &GitDiffer{}
	_, err := gd.Diff("--output=/tmp/evil")
	if err == nil {
		t.Fatal("expected error for leading-dash ref")
	}
	if !strings.Contains(err.Error(), "invalid ref") {
		t.Errorf("error = %q, want it to contain %q", err.Error(), "invalid ref")
	}
}

// runGit runs a git command in dir, failing the test on any error.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v (in %s): %v\n%s", args, dir, err, out)
	}
}

// initGitRepo creates a temp git repository with one committed file
// named fileName containing "line1", then stages a modification adding
// "line2" — the change `git diff --staged` reports. Identity, signing,
// and hooks config are set locally so the fixture never depends on the
// runner's global git config.
func initGitRepo(t *testing.T, fileName string) string {
	t.Helper()
	repo := t.TempDir()
	runGit(t, repo, "init")
	runGit(t, repo, "config", "user.email", "gaze@example.com")
	runGit(t, repo, "config", "user.name", "Gaze Test")
	runGit(t, repo, "config", "commit.gpgsign", "false")
	runGit(t, repo, "config", "core.hooksPath", filepath.Join(repo, ".git", "hooks"))
	file := filepath.Join(repo, fileName)
	if err := os.WriteFile(file, []byte("line1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", fileName)
	runGit(t, repo, "commit", "-m", "initial")
	if err := os.WriteFile(file, []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", fileName)
	return repo
}

// TestGitDiffer_DirRunsDiffInsideDir pins the design-D6 contract: with
// Dir set, the git subprocess runs inside Dir, not the process working
// directory. Both the Dir repo and the cwd repo carry a staged change to
// a differently named file, so a cwd-bound diff would report
// cwd_file.txt instead of the Dir repo's change.
func TestGitDiffer_DirRunsDiffInsideDir(t *testing.T) {
	dirRepo := initGitRepo(t, "dir_file.txt")
	cwdRepo := initGitRepo(t, "cwd_file.txt")

	// Point the process cwd at a different git repository with its own
	// staged change, so the assertions below prove where the diff ran.
	t.Chdir(cwdRepo)

	got, err := (&GitDiffer{Dir: dirRepo}).Diff("staged")
	if err != nil {
		t.Fatalf("Diff(%q) with Dir %s: %v", "staged", dirRepo, err)
	}
	if !strings.Contains(got, "dir_file.txt") {
		t.Errorf("diff output lacks the Dir repo's staged change to dir_file.txt:\n%s", got)
	}
	if !strings.Contains(got, "+line2") {
		t.Errorf("diff output lacks the staged +line2 modification:\n%s", got)
	}
	if strings.Contains(got, "cwd_file.txt") {
		t.Errorf("diff output contains the process-cwd repo's staged change to cwd_file.txt, so the diff did not run in Dir:\n%s", got)
	}
}

// TestGitDiffer_ZeroValueDiffsProcessCwd pins the field's default: a
// zero-value GitDiffer (empty Dir) diffs the process working directory,
// preserving the pre-Dir behavior byte-for-byte (design D6 scope
// boundary — flag-omitted gate behavior is untouched).
func TestGitDiffer_ZeroValueDiffsProcessCwd(t *testing.T) {
	cwdRepo := initGitRepo(t, "cwd_file.txt")
	t.Chdir(cwdRepo)

	got, err := (&GitDiffer{}).Diff("staged")
	if err != nil {
		t.Fatalf("Diff(%q) with zero-value GitDiffer: %v", "staged", err)
	}
	if !strings.Contains(got, "cwd_file.txt") {
		t.Errorf("zero-value differ must diff the process cwd repo; output lacks cwd_file.txt:\n%s", got)
	}
	if !strings.Contains(got, "+line2") {
		t.Errorf("diff output lacks the staged +line2 modification:\n%s", got)
	}
}

// TestGitDiffer_DirNotARepositoryFailsActionably pins AR-FR-002: a Dir
// that is not a git repository must propagate git's failure as an error
// naming the directory and stating it is not a git repository — the
// gate fails actionably instead of silently passing as an empty diff
// (git diff outside a repository falls back to --no-index mode, whose
// errors never mention the repository).
func TestGitDiffer_DirNotARepositoryFailsActionably(t *testing.T) {
	notARepo := t.TempDir() // no .git anywhere inside

	// Stop git's upward .git discovery at the temp root so the
	// not-a-repository outcome is deterministic even if a parent of the
	// temp tree were inside some git repository.
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(notARepo))

	got, err := (&GitDiffer{Dir: notARepo}).Diff("staged")
	if err == nil {
		t.Fatalf("Diff(%q) against non-git Dir %s succeeded with output %q; want git's failure propagated so the gate fails actionably",
			"staged", notARepo, got)
	}
	if !strings.Contains(err.Error(), "is not a git repository") {
		t.Errorf("error must state the directory is not a git repository, got: %v", err)
	}
	if !strings.Contains(err.Error(), notARepo) {
		t.Errorf("error must name the offending Dir %s, got: %v", notARepo, err)
	}
	if got != "" {
		t.Errorf("Diff returned output %q alongside the error; want no diff output", got)
	}
}
