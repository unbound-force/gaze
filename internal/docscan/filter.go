// Package docscan discovers and prioritizes documentation files.
package docscan

import (
	"path/filepath"

	"github.com/unbound-force/gaze/v2/internal/config"
	"github.com/unbound-force/gaze/v2/internal/pathglob"
)

// Filter returns true if the given relative path should be included
// in the document scan, based on the exclude/include patterns in cfg.
//
// Logic:
//  1. If include patterns are set, the file must match at least one
//     include pattern to be processed (overrides default full-repo scan).
//  2. If the file matches any exclude pattern, it is excluded.
//  3. Otherwise, the file is included.
func Filter(rel string, cfg *config.GazeConfig) bool {
	if cfg == nil {
		cfg = config.DefaultConfig()
	}

	docScan := cfg.Classification.DocScan

	// Normalize separators to forward slash for matching consistency.
	rel = filepath.ToSlash(rel)

	// Include override: if include patterns are set, file must match
	// at least one.
	if len(docScan.Include) > 0 {
		matched := false
		for _, pattern := range docScan.Include {
			if pathglob.Match(pattern, rel) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	// Exclude: if the file matches any exclude pattern, skip it.
	for _, pattern := range docScan.Exclude {
		if pathglob.Match(pattern, rel) {
			return false
		}
	}

	return true
}
