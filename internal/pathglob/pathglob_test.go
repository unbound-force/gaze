package pathglob

import (
	"path/filepath"
	"testing"
)

func TestMatch_Table(t *testing.T) {
	tests := []struct {
		pattern, rel string
		want         bool
	}{
		// Directory prefix (docscan's historical "dir/**" form).
		{".opencode/**", ".opencode", true},
		{".opencode/**", ".opencode/lib/a.ts", true},
		{".opencode/**", "src/.opencode.ts", false},
		{"vendor/**", "vendorx/a.go", false},
		// "**" anywhere.
		{"**/generated/**", "generated/a.go", true},
		{"**/generated/**", "pkg/x/generated/b.go", true},
		{"**/generated/**", "pkg/generatedx/b.go", false},
		{"src/**/*.ts", "src/a.ts", true},
		{"src/**/*.ts", "src/x/y/a.ts", true},
		{"src/**/*.ts", "src/x/y/a.js", false},
		{"**/*.pb.go", "api/v1/x.pb.go", true},
		{"**", "anything/at/all", true},
		// Plain globs.
		{"gen/*.go", "gen/a.go", true},
		{"gen/*.go", "gen/sub/a.go", false},
		{"*.md", "docs/a.md", true},
		{"LICENSE", "sub/LICENSE", true},
		{"CHANGELOG.md", "CHANGELOG.md", true},
		// Leading "./" on either side is ignored.
		{"./.opencode/**", ".opencode/a.ts", true},
		{".opencode/**", "./.opencode/a.ts", true},
		// Empty and malformed patterns never match.
		{"", "a.go", false},
		{"src/[bad", "src/[bad", false},
	}
	for _, tt := range tests {
		if got := Match(tt.pattern, tt.rel); got != tt.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tt.pattern, tt.rel, got, tt.want)
		}
	}
}

func TestMatchAny(t *testing.T) {
	pats := []string{"vendor/**", ".opencode/**"}
	if !MatchAny(pats, ".opencode/a.ts") {
		t.Error("MatchAny should match second pattern")
	}
	if MatchAny(pats, "src/a.ts") {
		t.Error("MatchAny should not match src/a.ts")
	}
	if MatchAny(nil, "src/a.ts") {
		t.Error("MatchAny with no patterns should not match")
	}
}

func TestValidate(t *testing.T) {
	valid := []string{".opencode/**", "**/gen/*.go", "LICENSE", "a/b/c"}
	for _, p := range valid {
		if err := Validate(p); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", p, err)
		}
	}
	invalid := []string{"", "  ", "/abs/**", "src/[bad"}
	for _, p := range invalid {
		if err := Validate(p); err == nil {
			t.Errorf("Validate(%q) = nil, want error", p)
		}
	}
}

func TestRel(t *testing.T) {
	root := filepath.FromSlash("/proj")
	tests := []struct {
		in, want string
	}{
		{filepath.FromSlash("/proj/src/a.ts"), "src/a.ts"},
		{filepath.FromSlash("/proj/src/a.ts") + ":12", "src/a.ts"},
		{filepath.FromSlash("/proj/src/a.ts") + ":12:4", "src/a.ts"},
		{"src/a.ts:7", "src/a.ts"},
		{"./src/a.ts", "src/a.ts"},
		{filepath.FromSlash("/elsewhere/a.ts"), "/elsewhere/a.ts"},
	}
	for _, tt := range tests {
		if got := Rel(root, tt.in); got != filepath.ToSlash(tt.want) {
			t.Errorf("Rel(%q, %q) = %q, want %q", root, tt.in, got, tt.want)
		}
	}
}
