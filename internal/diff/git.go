package diff

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// GitDiffer is a production Differ that shells out to git.
type GitDiffer struct {
	// Dir is the working directory the git subprocess runs in. When
	// empty, the diff runs in the process working directory — the
	// pre-existing behavior, preserved byte-for-byte. When non-empty,
	// the diff runs inside Dir, so a change gate directed at an
	// analysis root compares that tree instead of the invocation tree
	// (openspec analysis-root-argument design D6, AR-FR-002).
	Dir string
}

// Ensure GitDiffer satisfies Differ.
var _ Differ = (*GitDiffer)(nil)

// gitDiffTimeout bounds the git subprocess to prevent indefinite hangs
// from stalled NFS, pathological repos, or misbehaving external diff
// drivers configured via .gitattributes.
const gitDiffTimeout = 30 * time.Second

// Diff runs `git diff <ref> --unified=0` or `git diff --staged
// --unified=0` when ref is "staged", in the differ's Dir when set or
// the process working directory otherwise. Returns the raw diff output.
// A non-empty Dir that is not a git repository fails with an error
// naming it (AR-FR-002) rather than falling through to git's --no-index
// mode, whose errors never mention the missing repository.
func (g *GitDiffer) Diff(ref string) (string, error) {
	if strings.HasPrefix(ref, "-") {
		return "", fmt.Errorf("invalid ref %q: refs must not start with '-'", ref)
	}
	if _, err := exec.LookPath("git"); err != nil {
		return "", fmt.Errorf("git binary not found: --gate-on-change requires git")
	}

	// Pre-flight for a redirected diff (design D6, AR-FR-002): a Dir
	// that is not a git repository must fail the gate actionably. git
	// diff outside a repository silently falls back to --no-index mode,
	// whose errors ("error: unknown option `staged'") never mention the
	// repository, so ask git the repository question directly. An empty
	// Dir skips the probe and keeps the legacy behavior byte-for-byte.
	if g.Dir != "" && confirmsNotARepository(g.Dir) {
		return "", fmt.Errorf("git diff failed: %q is not a git repository", g.Dir)
	}

	ctx, cancel := context.WithTimeout(context.Background(), gitDiffTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", diffArgs(ref)...)
	// exec treats an empty Dir as the process working directory, so the
	// zero-value differ keeps today's behavior byte-for-byte.
	cmd.Dir = g.Dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("git diff timed out after %s", gitDiffTimeout)
		}
		if g.Dir != "" {
			// Name the working directory so every redirected failure is
			// actionable (AR-FR-002); the legacy message stays verbatim
			// for the empty-Dir case.
			return "", fmt.Errorf("git diff failed in %q: %s: %w", g.Dir, stderr.String(), err)
		}
		return "", fmt.Errorf("git diff failed: %s: %w", stderr.String(), err)
	}

	return stdout.String(), nil
}

// confirmsNotARepository reports whether git itself says dir is not a
// git repository. It backs the Dir pre-flight in Diff (AR-FR-002): git
// diff outside a repository falls back to --no-index mode, whose errors
// never mention the missing repository, so the gate asks git the
// repository question directly. The probe is best-effort — success,
// timeout, or any other failure (a broken repository config, for
// instance) returns false and defers to the diff itself, whose own
// failure names the Dir — so the affirmative message appears only when
// git stated the directory is not a repository. LC_ALL=C pins the
// message language so the signature match does not depend on the
// caller's locale.
func confirmsNotARepository(dir string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), gitDiffTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil {
		return false
	}
	if ctx.Err() == context.DeadlineExceeded {
		return false
	}
	return strings.Contains(stderr.String(), "not a git repository")
}

// diffArgs returns the git arguments for a diff against the given ref,
// using `--staged` when ref is "staged". `--no-ext-diff` disables
// external diff drivers, `-c core.quotepath=false` disables path
// quoting, and `--no-color` disables ANSI escapes, keeping output in the
// exact format the parser expects regardless of user git config.
func diffArgs(ref string) []string {
	if ref == "staged" {
		return []string{"-c", "core.quotepath=false", "diff", "--staged", "--unified=0", "--no-ext-diff", "--no-color"}
	}
	return []string{"-c", "core.quotepath=false", "diff", ref, "--unified=0", "--no-ext-diff", "--no-color"}
}
