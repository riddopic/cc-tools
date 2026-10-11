package skipregistry

import (
	"path/filepath"
	"strings"
)

// ExpandPrefixes resolves configured skip prefixes to cleaned absolute
// directories. A leading "~" or "~/" expands to home; such entries are dropped
// when home is empty. Entries that are still relative afterwards, including
// "~user" forms, are dropped.
func ExpandPrefixes(prefixes []string, home string) []DirectoryPath {
	var expanded []DirectoryPath
	for _, prefix := range prefixes {
		if prefix == "~" || strings.HasPrefix(prefix, "~/") {
			if home == "" {
				continue
			}
			prefix = filepath.Join(home, strings.TrimPrefix(prefix, "~"))
		}
		if !filepath.IsAbs(prefix) {
			continue
		}
		expanded = append(expanded, DirectoryPath(filepath.Clean(prefix)))
	}
	return expanded
}

// ApplyPrefixes marks lint and test as skipped when dir is one of prefixes or
// lies below one, reporting the matching prefix as the source. Decisions a
// registry entry already made are kept, so the nearer entry stays the source.
// Prefixes never silence nudges.
func (s *EffectiveSkips) ApplyPrefixes(dir DirectoryPath, prefixes []DirectoryPath) {
	prefix, ok := MatchPrefix(dir, prefixes)
	if !ok {
		return
	}
	s.decide(SkipTypeLint, prefix)
	s.decide(SkipTypeTest, prefix)
}

// MatchPrefix returns the first of prefixes that dir is or lies below.
func MatchPrefix(dir DirectoryPath, prefixes []DirectoryPath) (DirectoryPath, bool) {
	for _, prefix := range prefixes {
		if withinRoot(dir.String(), prefix.String()) {
			return prefix, true
		}
	}
	return "", false
}
