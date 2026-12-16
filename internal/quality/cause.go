package quality

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Cause-sanitization values (specs/041-ssa-go127-degradation/contracts/
// cause-format.md FR-006 plus the binding spec-review escalation constraints).
//
// The family is the canonical SanitizeCause implementation relocated from
// internal/provider/goprovider/contract.go (T016) in T017: cause capture
// happens in Assess, which lives in this package, and goprovider already
// imports quality — keeping the sanitizer here lets the quality pipeline and
// the goprovider threading (T018/T019) share one implementation without an
// import cycle.
const (
	// maxCauseRunes is the rule 4 cap on a sanitized cause; the truncation
	// marker counts inside the cap.
	maxCauseRunes = 200

	// unknownCause is the rule 5 fallback when a raw error carries no
	// renderable content.
	unknownCause = "unknown"

	// causeEllipsis (U+2026) marks a truncated cause.
	causeEllipsis = "…"

	// scrubbedPathToken replaces non-module absolute and "~/" path tokens so
	// no runner filesystem layout (GOROOT, GOPATH, GOCACHE, home, /tmp)
	// survives into a cause.
	scrubbedPathToken = "<path>"
)

// causeCSI matches one ANSI CSI escape sequence: ESC "[", parameter bytes
// (0x30–0x3F), optional intermediate bytes (0x20–0x2F), and a final byte
// (0x40–0x7E) — e.g. "\x1b[31m", "\x1b[1;32m", "\x1b[0m".
var causeCSI = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

// causePathToken matches a path-shaped token in a single-line cause: an
// optional leading delimiter (whitespace, an opening bracket or quote, "=",
// ",", or ";") followed by an absolute Unix path or a "~/" home path. The
// delimiter is captured so the rewriter can re-emit it; every delimiter is a
// single ASCII byte, so a match can be split with a one-byte slice. Colons
// are excluded from the token body on purpose — they keep ":line:col"
// suffixes visible — which also keeps "http://…" URLs unmatched.
var causePathToken = regexp.MustCompile("(^|[ \\t(\\[{\"'`=,;])(~?/[A-Za-z0-9._@=+~/-]+)")

// SanitizeCause renders a raw SSA-degradation error as a one-line, human
// readable cause per specs/041-ssa-go127-degradation/contracts/cause-format.md
// (FR-006) and the binding sanitization constraints from the spec-review
// escalation: only the first line of the raw error survives (stack traces are
// trimmed), ANSI escape sequences and control characters are stripped
// wherever they appear — including before the first newline and inside what
// becomes the 200-rune window — surrounding whitespace is trimmed, absolute
// paths under moduleDir are replaced with the "."-relative form, every
// remaining absolute or "~/" path is replaced with scrubbedPathToken so no
// runner filesystem layout leaks, and the result is capped at 200 runes,
// ending in "…" (U+2026) when truncated. An empty, whitespace-only, or
// control-only raw error renders as "unknown". HTML and markdown
// metacharacters pass through untouched; escaping is a render-surface duty
// (T021–T023).
func SanitizeCause(cause, moduleDir string) string {
	line := firstLine(cause)
	// Strip ANSI sequences before generic control characters: removing the
	// ESC byte alone would leave the CSI payload ("[31m") visible.
	line = stripANSIEscapes(line)
	line = stripControlChars(line)
	line = strings.TrimSpace(line)
	if line == "" {
		return unknownCause
	}
	// Relativization runs before (per token, inside) scrubbing so a moduleDir
	// under /home still relativizes instead of being scrubbed as a home path.
	return capCauseRunes(relativizeAndScrubPaths(line, moduleDir))
}

// firstLine returns the portion of s before the first "\n". Stack traces and
// continuation lines are discarded (cause-format rule 1).
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// stripANSIEscapes removes ANSI CSI escape sequences from s.
func stripANSIEscapes(s string) string {
	return causeCSI.ReplaceAllString(s, "")
}

// stripControlChars removes Unicode control characters (Cc — e.g. "\r",
// "\x00", a bare ESC) from s wherever they appear.
func stripControlChars(s string) string {
	if !strings.ContainsFunc(s, unicode.IsControl) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// relativizeAndScrubPaths rewrites every path token in the single-line cause:
// a token that is moduleDir or falls under it becomes "."-relative (so a
// moduleDir under /home still relativizes), and every other absolute or "~/"
// token is replaced with scrubbedPathToken. A path outside moduleDir that
// merely shares a prefix ("/srv/modular" for moduleDir "/srv/mod") is
// scrubbed, never relativized.
func relativizeAndScrubPaths(s, moduleDir string) string {
	// Normalize away trailing separators so "/srv/mod/" behaves like
	// "/srv/mod"; a root moduleDir ("/") normalizes to "" and scrub-only.
	moduleDir = strings.TrimRight(moduleDir, "/")
	return causePathToken.ReplaceAllStringFunc(s, func(match string) string {
		delim, token := splitPathToken(match)
		if rel, ok := relativizeModulePath(token, moduleDir); ok {
			return delim + rel
		}
		return delim + scrubbedPathToken
	})
}

// splitPathToken splits a causePathToken match into its leading delimiter
// and the path token. The delimiter is empty when the match is anchored at
// the start of the cause.
func splitPathToken(match string) (delim, token string) {
	if strings.HasPrefix(match, "~") || strings.HasPrefix(match, "/") {
		return "", match
	}
	return match[:1], match[1:]
}

// relativizeModulePath reports whether token is moduleDir itself or falls
// under it, returning the "."-relative form when it does. The segment
// boundary check (the token must end at moduleDir or continue with "/")
// keeps a longer path that merely shares a prefix from being relativized.
func relativizeModulePath(token, moduleDir string) (string, bool) {
	if moduleDir == "" || !strings.HasPrefix(token, moduleDir) {
		return "", false
	}
	rest := token[len(moduleDir):]
	if rest != "" && rest[0] != '/' {
		return "", false
	}
	return "." + rest, true
}

// capCauseRunes caps s at maxCauseRunes runes. A truncated cause ends in
// causeEllipsis with the marker counted inside the cap; a cause at or under
// the cap passes through unchanged with no marker.
func capCauseRunes(s string) string {
	if utf8.RuneCountInString(s) <= maxCauseRunes {
		return s
	}
	r := []rune(s)
	return string(r[:maxCauseRunes-1]) + causeEllipsis
}
