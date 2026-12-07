// Package pathglob matches slash-separated, root-relative paths against
// glob patterns. It backs both the docscan exclude/include lists and the
// analyzer-wide exclude list in .gaze.yaml.
//
// Pattern syntax:
//   - "**" as a whole segment matches zero or more path segments, anywhere
//     in the pattern ("vendor/**", "**/generated/**").
//   - Any other segment is matched with path.Match ("*.go", "gen_?.ts").
//   - A pattern without "/" also matches the base name of the path, so
//     "LICENSE" matches "sub/LICENSE".
package pathglob

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Match reports whether the root-relative, slash-separated path rel
// matches pattern. A malformed pattern never matches; use Validate to
// reject one up front.
func Match(pattern, rel string) bool {
	pattern = strings.TrimPrefix(pattern, "./")
	rel = strings.TrimPrefix(rel, "./")
	if pattern == "" {
		return false
	}

	if matchSegments(strings.Split(pattern, "/"), strings.Split(rel, "/")) {
		return true
	}

	// Patterns without a separator also match the base name.
	if !strings.Contains(pattern, "/") {
		ok, err := path.Match(pattern, path.Base(rel))
		return err == nil && ok
	}
	return false
}

// MatchAny reports whether rel matches at least one of patterns.
func MatchAny(patterns []string, rel string) bool {
	for _, p := range patterns {
		if Match(p, rel) {
			return true
		}
	}
	return false
}

// matchSegments matches pattern segments against path segments, letting a
// "**" segment consume zero or more path segments.
func matchSegments(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			// Collapse consecutive "**" segments.
			for len(pat) > 0 && pat[0] == "**" {
				pat = pat[1:]
			}
			if len(pat) == 0 {
				return true
			}
			for i := 0; i <= len(segs); i++ {
				if matchSegments(pat, segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 {
			return false
		}
		ok, err := path.Match(pat[0], segs[0])
		if err != nil || !ok {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

// Validate returns an error when pattern is empty, absolute, or contains
// invalid glob syntax.
func Validate(pattern string) error {
	if strings.TrimSpace(pattern) == "" {
		return fmt.Errorf("empty pattern")
	}
	if strings.HasPrefix(pattern, "/") || filepath.IsAbs(pattern) {
		return fmt.Errorf("pattern %q must be relative to the project root", pattern)
	}
	for _, seg := range strings.Split(pattern, "/") {
		if _, err := path.Match(seg, ""); err != nil {
			return fmt.Errorf("pattern %q: %w", pattern, err)
		}
	}
	return nil
}

// locationSuffix matches a trailing ":line" or ":line:col" location.
var locationSuffix = regexp.MustCompile(`(:\d+){1,2}$`)

// Rel normalizes a file path or "file:line[:col]" location reported by a
// provider into a root-relative, slash-separated path suitable for Match.
// Absolute paths are made relative to root; paths outside root, and
// relative paths, are returned cleaned and slash-separated.
func Rel(root, p string) string {
	p = locationSuffix.ReplaceAllString(p, "")
	if filepath.IsAbs(p) && root != "" {
		if r, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(r, "..") {
			p = r
		}
	}
	return strings.TrimPrefix(filepath.ToSlash(filepath.Clean(p)), "./")
}
