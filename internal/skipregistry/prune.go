package skipregistry

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
)

// DirExists reports whether path exists. It reports true for any error other
// than "does not exist", so pruning never removes an entry it cannot prove is
// gone.
func DirExists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// Prune removes registry entries whose directory exists reports missing and
// returns the removed paths in sorted order. With dryRun the registry is read
// fresh from storage and left unchanged.
func (r *JSONRegistry) Prune(ctx context.Context, exists func(string) bool, dryRun bool) ([]DirectoryPath, error) {
	if dryRun {
		if err := r.Reload(ctx); err != nil {
			return nil, err
		}
		r.mu.RLock()
		defer r.mu.RUnlock()
		return missingEntries(r.cache, exists), nil
	}

	var removed []DirectoryPath
	err := r.mutate(ctx, func(data RegistryData) (bool, error) {
		removed = deleteMissing(data, exists)
		return len(removed) > 0, nil
	})
	if err != nil {
		return nil, err
	}
	return removed, nil
}

// PruneOnWrite makes every registry write also drop entries whose directory
// exists reports missing, so the registry does not grow without bound as
// directories such as worktrees are deleted.
func (r *JSONRegistry) PruneOnWrite(exists func(string) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneExists = exists
}

// withPrune wraps fn so it also prunes missing entries when PruneOnWrite is set.
func (r *JSONRegistry) withPrune(fn func(RegistryData) (bool, error)) func(RegistryData) (bool, error) {
	exists := r.pruneExists
	if exists == nil {
		return fn
	}
	return func(data RegistryData) (bool, error) {
		changed, err := fn(data)
		if err != nil {
			return false, err
		}
		pruned := deleteMissing(data, exists)
		return changed || len(pruned) > 0, nil
	}
}

// missingEntries returns the sorted paths in data whose directory is missing.
func missingEntries(data RegistryData, exists func(string) bool) []DirectoryPath {
	var missing []DirectoryPath
	for path := range data {
		if !exists(path) {
			missing = append(missing, DirectoryPath(path))
		}
	}
	slices.Sort(missing)
	return missing
}

// deleteMissing removes entries whose directory is missing and returns them.
func deleteMissing(data RegistryData, exists func(string) bool) []DirectoryPath {
	missing := missingEntries(data, exists)
	for _, path := range missing {
		delete(data, path.String())
	}
	return missing
}
