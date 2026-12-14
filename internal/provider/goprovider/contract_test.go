package goprovider

import (
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// sanitizeCause tests (T014)
//
// These tables pin the cause-format contract from
// specs/041-ssa-go127-degradation/contracts/cause-format.md (FR-006) plus the
// binding sanitization constraints approved in the spec-review escalation:
//
//   - one line only (stack traces trimmed), surrounding whitespace trimmed
//   - absolute paths under moduleDir replaced with the "."-relative form
//   - non-module absolute paths (GOROOT, GOPATH, GOCACHE, home, /tmp) scrubbed
//   - control characters and ANSI escape sequences stripped
//   - capped at 200 runes, ending in "…" (U+2026) when truncated
//   - empty or whitespace-only input renders as "unknown"
//   - HTML/markdown metacharacters are NOT escaped here; the render surfaces
//     (T021–T023) own escaping
//
// TDD sequencing (T014 → T016): sanitizeCause is currently a compile-enabling
// stub that returns its input unchanged. Rows whose sanitized result differs
// from the raw cause are EXPECTED-RED until T016 implements the contract. The
// guard rows (plain passthrough, the exactly-200-rune boundary, metacharacter
// preservation, empty moduleDir) already pass against the stub and MUST keep
// passing once the real implementation lands.
// ---------------------------------------------------------------------------

// TestSanitizeCause_ContractRules pins the exact sanitized output for each
// FR-006 rule, the control-character stripping constraint, and the
// escaping-is-not-sanitizeCause's-job constraint.
func TestSanitizeCause_ContractRules(t *testing.T) {
	tests := []struct {
		name      string
		cause     string
		moduleDir string
		want      string
	}{
		{
			name:      "plain single-line message passes through unchanged",
			cause:     "cannot load package example.com/foo: no Go files",
			moduleDir: "/srv/mod",
			want:      "cannot load package example.com/foo: no Go files",
		},
		{
			name: "multi-line panic keeps only the first line, stack trace trimmed",
			cause: `panic: runtime error: index out of range [7] with length 3

goroutine 1 [running]:
github.com/unbound-force/gaze/v2/internal/quality.Foo(...)
	/srv/mod/internal/quality/pairing.go:212 +0x18
exit status 2`,
			moduleDir: "/srv/mod",
			want:      "panic: runtime error: index out of range [7] with length 3",
		},
		{
			name:      "leading and trailing whitespace trimmed",
			cause:     "  \tcannot load package: no Go files in directory \t ",
			moduleDir: "/srv/mod",
			want:      "cannot load package: no Go files in directory",
		},
		{
			// The cap is rune-aware: 199 content runes plus the 1-rune
			// marker make exactly 200 runes (contract rule 4).
			name:      "over-cap ASCII input truncated to 200 runes with ellipsis marker",
			cause:     strings.Repeat("x", 250),
			moduleDir: "/srv/mod",
			want:      strings.Repeat("x", 199) + "…",
		},
		{
			// Every rune is 3 bytes, so any byte-based cut near the limit
			// would split a rune mid-character; only rune-aware truncation
			// produces this exact value.
			name:      "over-cap multi-byte input truncated rune-aware",
			cause:     strings.Repeat("日", 250),
			moduleDir: "/srv/mod",
			want:      strings.Repeat("日", 199) + "…",
		},
		{
			name:      "exactly 200 runes pass through unchanged, no marker",
			cause:     strings.Repeat("y", 200),
			moduleDir: "/srv/mod",
			want:      strings.Repeat("y", 200),
		},
		{
			name:      "201 runes truncated to 200 runes including the marker",
			cause:     strings.Repeat("z", 201),
			moduleDir: "/srv/mod",
			want:      strings.Repeat("z", 199) + "…",
		},
		{
			name:      "empty cause falls back to unknown",
			cause:     "",
			moduleDir: "/srv/mod",
			want:      "unknown",
		},
		{
			name:      "whitespace-only single-line cause falls back to unknown",
			cause:     "   \t   ",
			moduleDir: "/srv/mod",
			want:      "unknown",
		},
		{
			name:      "whitespace-only multi-line cause falls back to unknown",
			cause:     " \n\t \n",
			moduleDir: "/srv/mod",
			want:      "unknown",
		},
		{
			name:      "absolute path under moduleDir replaced with dot-relative form",
			cause:     "cannot parse /srv/mod/internal/foo/bar.go:12:5: unexpected token",
			moduleDir: "/srv/mod",
			want:      "cannot parse ./internal/foo/bar.go:12:5: unexpected token",
		},
		{
			// Relativization wins over the home-path scrub: the path is
			// under moduleDir even though moduleDir itself lives under
			// /home, and the result leaks no absolute prefix.
			name:      "moduleDir under home directory still relativizes",
			cause:     "cannot open /home/runner/gaze/internal/baz/qux.go: no such file or directory",
			moduleDir: "/home/runner/gaze",
			want:      "cannot open ./internal/baz/qux.go: no such file or directory",
		},
		{
			name:      "multiple moduleDir paths each relativized",
			cause:     "cannot parse /srv/mod/internal/a.go:1:1: e1 and /srv/mod/internal/b.go:2:2: e2",
			moduleDir: "/srv/mod",
			want:      "cannot parse ./internal/a.go:1:1: e1 and ./internal/b.go:2:2: e2",
		},
		{
			// Control char preceding the first \n: neither the \r nor any
			// later line may survive.
			name:      "carriage return before the first newline does not survive",
			cause:     "line one\r\nline two\nline three",
			moduleDir: "/srv/mod",
			want:      "line one",
		},
		{
			name:      "interior carriage return stripped",
			cause:     "error: write\rfailed",
			moduleDir: "/srv/mod",
			want:      "error: writefailed",
		},
		{
			name:      "interior NUL byte stripped",
			cause:     "fatal\x00error: nil pointer dereference",
			moduleDir: "/srv/mod",
			want:      "fatalerror: nil pointer dereference",
		},
		{
			// The NUL sits at rune 101, inside the 200-rune window, and
			// must vanish while the surrounding text survives.
			name:      "NUL byte inside the 200-rune window stripped",
			cause:     strings.Repeat("a", 100) + "\x00" + strings.Repeat("b", 50),
			moduleDir: "/srv/mod",
			want:      strings.Repeat("a", 100) + strings.Repeat("b", 50),
		},
		{
			// CSI sequences — plain ("\x1b[31m") and parameterized
			// ("\x1b[1;32m") — are removed whole, including the reset.
			name:      "ANSI CSI escape sequences stripped",
			cause:     "\x1b[31mfatal: \x1b[1;32mSSA build failed\x1b[0m",
			moduleDir: "/srv/mod",
			want:      "fatal: SSA build failed",
		},
		{
			// Stripping everything leaves an empty result, which rule 5
			// replaces with "unknown" — a cause is never empty.
			name:      "control-only cause falls back to unknown",
			cause:     "\x00",
			moduleDir: "/srv/mod",
			want:      "unknown",
		},
		{
			// Escaping <, >, &, backticks, and [link](syntax) belongs to the
			// render surfaces (T021–T023); this row pins a stable raw string
			// for their tests.
			name:      "HTML and markdown metacharacters left intact",
			cause:     "<script>alert(1)</script>; run `gaze report` & see [docs](http://example.com)",
			moduleDir: "/srv/mod",
			want:      "<script>alert(1)</script>; run `gaze report` & see [docs](http://example.com)",
		},
		{
			// Guard against a naive strings.ReplaceAll with an empty
			// moduleDir, which would insert "." between every rune.
			name:      "empty moduleDir relativizes nothing",
			cause:     "cannot parse internal/foo/bar.go: bad syntax",
			moduleDir: "",
			want:      "cannot parse internal/foo/bar.go: bad syntax",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizeCause(tt.cause, tt.moduleDir)
			if got != tt.want {
				t.Errorf("sanitizeCause(%q, %q) = %q, want %q", tt.cause, tt.moduleDir, got, tt.want)
			}
		})
	}
}

// TestSanitizeCause_ScrubsNonModuleAbsolutePaths pins the escalation
// constraint that runner filesystem layout (GOROOT, GOPATH, GOCACHE, the home
// directory in both /home/… and ~/… forms, and /tmp) never survives into a
// cause. contracts/cause-format.md does not fix a replacement token for these
// paths, so each row asserts the observable requirement — the class prefix
// must not appear — plus that the non-path message text is retained.
func TestSanitizeCause_ScrubsNonModuleAbsolutePaths(t *testing.T) {
	tests := []struct {
		name      string
		cause     string
		moduleDir string
		keep      string   // non-path fragment that must survive the scrub
		forbidden []string // path-class substrings that must not survive
	}{
		{
			name:      "GOROOT path scrubbed",
			cause:     "panic: runtime error in /usr/local/go/src/runtime/panic.go:770",
			moduleDir: "/srv/mod",
			keep:      "panic: runtime error in",
			forbidden: []string{"/usr/local/go"},
		},
		{
			name:      "GOPATH path scrubbed",
			cause:     "build error in /home/runner/go/pkg/mod/github.com/dep/dep@v1.2.3/util.go",
			moduleDir: "/srv/mod",
			keep:      "build error in",
			forbidden: []string{"/home/runner"},
		},
		{
			name:      "GOCACHE path scrubbed",
			cause:     "compile cache read failed: /home/runner/.cache/go-build/abc/def",
			moduleDir: "/srv/mod",
			keep:      "compile cache read failed",
			forbidden: []string{"/home/runner"},
		},
		{
			name:      "home directory absolute path scrubbed",
			cause:     "cannot read /home/runner/secrets/config.yaml: permission denied",
			moduleDir: "/srv/mod",
			keep:      "permission denied",
			forbidden: []string{"/home/runner"},
		},
		{
			name:      "home directory tilde path scrubbed",
			cause:     "failed to load ~/secrets/config.yaml: no such file",
			moduleDir: "/srv/mod",
			keep:      "failed to load",
			forbidden: []string{"~/"},
		},
		{
			name:      "tmp path scrubbed",
			cause:     "cannot stat /tmp/gaze-build-42/parser.go: no such file",
			moduleDir: "/srv/mod",
			keep:      "no such file",
			forbidden: []string{"/tmp"},
		},
		{
			// The path shares its basename with a module file but lives
			// outside moduleDir: it must not be relativized (no
			// "./internal/foo/bar.go" claim) and, being a home path, must
			// not survive as an absolute path either.
			name:      "same-basename path outside moduleDir not relativized",
			cause:     "cannot parse /home/runner/other/internal/foo/bar.go: bad syntax",
			moduleDir: "/home/runner/gaze",
			keep:      "bad syntax",
			forbidden: []string{"./internal/foo/bar.go", "/home/runner"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizeCause(tt.cause, tt.moduleDir)
			if got == "" {
				t.Fatalf("sanitizeCause(%q, %q) = empty string, want non-empty", tt.cause, tt.moduleDir)
			}
			for _, leak := range tt.forbidden {
				if strings.Contains(got, leak) {
					t.Errorf("sanitizeCause(%q, %q) = %q, which still leaks %q", tt.cause, tt.moduleDir, got, leak)
				}
			}
			if !strings.Contains(got, tt.keep) {
				t.Errorf("sanitizeCause(%q, %q) = %q, want it to retain %q", tt.cause, tt.moduleDir, got, tt.keep)
			}
		})
	}
}

// TestSanitizeCause_T016Boundaries pins the relativization and scrubbing
// boundaries the T014 tables exercise only implicitly: start-anchored path
// tokens, the exact-moduleDir token, the moduleDir segment boundary (a
// same-prefix path outside moduleDir is scrubbed, never relativized), the
// empty-moduleDir guard inside the token rewriter, trailing-separator
// normalization of moduleDir, and consecutive path tokens.
func TestSanitizeCause_T016Boundaries(t *testing.T) {
	tests := []struct {
		name      string
		cause     string
		moduleDir string
		want      string
	}{
		{
			name:      "cause starting with a module path relativizes",
			cause:     "/srv/mod/cmd/x/main.go: bad import",
			moduleDir: "/srv/mod",
			want:      "./cmd/x/main.go: bad import",
		},
		{
			name:      "bare moduleDir mention becomes dot",
			cause:     "error in /srv/mod",
			moduleDir: "/srv/mod",
			want:      "error in .",
		},
		{
			name:      "same-prefix path outside moduleDir scrubbed, not relativized",
			cause:     "cannot parse /srv/modular/thing.go: bad syntax",
			moduleDir: "/srv/mod",
			want:      "cannot parse <path>: bad syntax",
		},
		{
			name:      "empty moduleDir still scrubs absolute paths",
			cause:     "cannot read /home/runner/app.conf: permission denied",
			moduleDir: "",
			want:      "cannot read <path>: permission denied",
		},
		{
			name:      "moduleDir with trailing slash relativizes like the bare form",
			cause:     "cannot parse /srv/mod/internal/foo/bar.go:12:5: unexpected token",
			moduleDir: "/srv/mod/",
			want:      "cannot parse ./internal/foo/bar.go:12:5: unexpected token",
		},
		{
			name:      "consecutive absolute paths each scrubbed",
			cause:     "cannot stat /tmp/a /tmp/b: no such file",
			moduleDir: "/srv/mod",
			want:      "cannot stat <path> <path>: no such file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizeCause(tt.cause, tt.moduleDir)
			if got != tt.want {
				t.Errorf("sanitizeCause(%q, %q) = %q, want %q", tt.cause, tt.moduleDir, got, tt.want)
			}
		})
	}
}
