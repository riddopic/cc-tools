package skipregistry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/riddopic/cc-tools/internal/shared"
)

// JSONRegistry is the concrete implementation with thread safety backed by JSON storage.
type JSONRegistry struct {
	mu      sync.RWMutex
	storage Storage
	cache   RegistryData
	loaded  bool
	// pruneExists, when set, drops entries whose directory is missing on
	// every write. See PruneOnWrite.
	pruneExists func(string) bool
}

// NewRegistry creates a new registry with the given storage backend.
func NewRegistry(storage Storage) *JSONRegistry {
	return &JSONRegistry{
		mu:      sync.RWMutex{},
		storage: storage,
		cache:   make(RegistryData),
		loaded:  false,

		pruneExists: nil,
	}
}

// ensureLoaded loads the registry from storage if not already loaded.
func (r *JSONRegistry) ensureLoaded(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.loaded {
		return nil
	}

	data, err := r.storage.Load(ctx)
	if err != nil {
		// If file doesn't exist, start with empty registry
		if errors.Is(err, ErrNotFound) {
			r.cache = make(RegistryData)
			r.loaded = true
			return nil
		}
		return fmt.Errorf("load registry: %w", err)
	}

	r.cache = data
	r.loaded = true
	return nil
}

// IsSkipped checks if a directory has a specific skip type configured.
func (r *JSONRegistry) IsSkipped(ctx context.Context, dir DirectoryPath, skipType SkipType) (bool, error) {
	if err := dir.Validate(); err != nil {
		return false, fmt.Errorf("%w: %w", ErrInvalidPath, err)
	}

	if err := r.ensureLoaded(ctx); err != nil {
		return false, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	types, exists := r.cache[dir.String()]
	if !exists {
		return false, nil
	}

	// Check if the skip type exists
	for _, t := range types {
		st, parseErr := ParseSkipType(t)
		if parseErr != nil {
			continue
		}
		if st == skipType {
			return true, nil
		}
	}

	return false, nil
}

// GetSkipTypes returns all skip types configured for a directory.
func (r *JSONRegistry) GetSkipTypes(ctx context.Context, dir DirectoryPath) ([]SkipType, error) {
	if err := dir.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPath, err)
	}

	if err := r.ensureLoaded(ctx); err != nil {
		return nil, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	types, exists := r.cache[dir.String()]
	if !exists {
		return []SkipType{}, nil
	}

	// Convert strings to SkipTypes
	skipTypes, err := normalizeSkipTypes(types)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRegistryCorrupted, err)
	}

	return skipTypes, nil
}

// ListAll returns all directories and their skip configurations.
func (r *JSONRegistry) ListAll(ctx context.Context) ([]RegistryEntry, error) {
	if err := r.ensureLoaded(ctx); err != nil {
		return nil, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	entries := make([]RegistryEntry, 0, len(r.cache))
	for path, types := range r.cache {
		skipTypes, err := normalizeSkipTypes(types)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrRegistryCorrupted, err)
		}

		entries = append(entries, RegistryEntry{
			Path:  DirectoryPath(path),
			Types: skipTypes,
		})
	}

	return entries, nil
}

// AddSkip adds a skip type to a directory.
func (r *JSONRegistry) AddSkip(ctx context.Context, dir DirectoryPath, skipType SkipType) error {
	if err := dir.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPath, err)
	}

	return r.mutate(ctx, func(data RegistryData) (bool, error) {
		return addSkipTypes(data, dir.String(), ExpandSkipType(skipType))
	})
}

// RemoveSkip removes a skip type from a directory.
func (r *JSONRegistry) RemoveSkip(ctx context.Context, dir DirectoryPath, skipType SkipType) error {
	if err := dir.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPath, err)
	}

	return r.mutate(ctx, func(data RegistryData) (bool, error) {
		return removeSkipTypes(data, dir.String(), ExpandSkipType(skipType))
	})
}

// Clear removes all skip configurations for a directory.
func (r *JSONRegistry) Clear(ctx context.Context, dir DirectoryPath) error {
	if err := dir.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPath, err)
	}

	return r.mutate(ctx, func(data RegistryData) (bool, error) {
		if _, exists := data[dir.String()]; !exists {
			return false, nil
		}
		delete(data, dir.String())
		return true, nil
	})
}

// Reload discards the cached registry so the next read comes from storage.
func (r *JSONRegistry) Reload(ctx context.Context) error {
	r.mu.Lock()
	r.loaded = false
	r.mu.Unlock()
	return r.ensureLoaded(ctx)
}

// mutate applies fn to the registry and persists the result. Storage that
// implements Updater re-reads and writes under a cross-process lock, so
// concurrent cc-tools processes cannot drop each other's entries. Other
// storage falls back to modifying a copy of the cache and saving it.
func (r *JSONRegistry) mutate(ctx context.Context, fn func(RegistryData) (bool, error)) error {
	if updater, ok := r.storage.(Updater); ok {
		r.mu.Lock()
		defer r.mu.Unlock()

		fn = r.withPrune(fn)

		data, err := updater.Update(ctx, fn)
		if err != nil {
			return fmt.Errorf("update registry: %w", err)
		}
		r.cache = data
		r.loaded = true
		return nil
	}

	if err := r.ensureLoaded(ctx); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	fn = r.withPrune(fn)
	working := cloneRegistryData(r.cache)
	changed, err := fn(working)
	if err != nil || !changed {
		return err
	}

	if saveErr := r.storage.Save(ctx, working); saveErr != nil {
		return fmt.Errorf("save registry: %w", saveErr)
	}
	r.cache = working
	return nil
}

// addSkipTypes adds types to the entry for key, reporting whether any were new.
func addSkipTypes(data RegistryData, key string, types []SkipType) (bool, error) {
	skipTypes, err := normalizeSkipTypes(data[key])
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrRegistryCorrupted, err)
	}

	modified := false
	for _, typeToAdd := range types {
		if !containsSkipType(skipTypes, typeToAdd) {
			skipTypes = append(skipTypes, typeToAdd)
			modified = true
		}
	}

	if modified {
		data[key] = skipTypesToStrings(skipTypes)
	}
	return modified, nil
}

// removeSkipTypes removes types from the entry for key, dropping the entry once
// it is empty, and reports whether anything was removed.
func removeSkipTypes(data RegistryData, key string, types []SkipType) (bool, error) {
	current, exists := data[key]
	if !exists {
		return false, nil
	}

	skipTypes, err := normalizeSkipTypes(current)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrRegistryCorrupted, err)
	}

	modified := false
	for _, typeToRemove := range types {
		if containsSkipType(skipTypes, typeToRemove) {
			skipTypes = removeSkipType(skipTypes, typeToRemove)
			modified = true
		}
	}

	if !modified {
		return false, nil
	}
	if len(skipTypes) == 0 {
		delete(data, key)
	} else {
		data[key] = skipTypesToStrings(skipTypes)
	}
	return true, nil
}

// cloneRegistryData returns a deep copy of data.
func cloneRegistryData(data RegistryData) RegistryData {
	clone := make(RegistryData, len(data))
	for key, types := range data {
		clone[key] = append([]string(nil), types...)
	}
	return clone
}

// Helper function to get the registry file path.
func getRegistryPath() string {
	return filepath.Clean(filepath.Join(shared.ConfigDir(), "skip-registry.json"))
}

// migrateRegistryIfNeeded copies skip-registry.json from ~/.claude/ to the
// new config dir if the old file exists and the new one does not.
func migrateRegistryIfNeeded() {
	newPath := getRegistryPath()
	if _, err := os.Stat(newPath); err == nil {
		return // new file already exists
	}
	if strings.Contains(newPath, "..") {
		return
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return
	}

	oldPath := filepath.Join(home, ".claude", "skip-registry.json")

	data, err := os.ReadFile(oldPath) // #nosec G304 - file path is constructed from home dir
	if err != nil {
		return // old file doesn't exist or unreadable
	}

	dir := filepath.Dir(newPath)
	_ = os.MkdirAll(dir, 0o750)
	// #nosec G703 - path from ConfigDir() + hardcoded name, validated above.
	_ = os.WriteFile(newPath, data, 0o600)
}
