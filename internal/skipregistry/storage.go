package skipregistry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/riddopic/cc-tools/internal/shared"
)

// JSONStorage implements Storage using JSON files.
type JSONStorage struct {
	fs       shared.RegistryFS
	filePath string
}

// Compile-time interface checks.
var (
	_ Storage = (*JSONStorage)(nil)
	_ Updater = (*JSONStorage)(nil)
)

// NewJSONStorage creates a new JSON storage backend.
func NewJSONStorage(fs shared.RegistryFS, filePath string) *JSONStorage {
	return &JSONStorage{
		fs:       fs,
		filePath: filePath,
	}
}

// Load reads the registry from the JSON file.
func (s *JSONStorage) Load(_ context.Context) (RegistryData, error) {
	// Read the file
	data, err := s.fs.ReadFile(s.filePath)
	if err != nil {
		// Check if file doesn't exist using errors.Is to handle wrapped errors
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("read registry file: %w", err)
	}

	// Parse JSON
	var registry RegistryData
	if len(data) == 0 {
		// Empty file, return empty registry
		return make(RegistryData), nil
	}

	if unmarshalErr := json.Unmarshal(data, &registry); unmarshalErr != nil {
		return nil, fmt.Errorf("parse registry JSON: %w", unmarshalErr)
	}

	if registry == nil {
		registry = make(RegistryData)
	}

	return registry, nil
}

// Save atomically writes the registry to the JSON file while holding the
// registry lock.
func (s *JSONStorage) Save(_ context.Context, data RegistryData) error {
	return s.withLock(func() error {
		return s.write(data)
	})
}

// Update applies fn to the registry while holding the registry lock. The file
// is re-read under the lock, so entries other processes wrote since this one
// last loaded are merged instead of overwritten. fn reports whether it changed
// the data; unchanged data is not written. Update returns the registry as it
// stands on disk afterwards.
func (s *JSONStorage) Update(
	ctx context.Context,
	fn func(RegistryData) (bool, error),
) (RegistryData, error) {
	var result RegistryData
	err := s.withLock(func() error {
		data, loadErr := s.Load(ctx)
		if errors.Is(loadErr, ErrNotFound) {
			data, loadErr = make(RegistryData), nil
		}
		if loadErr != nil {
			return loadErr
		}

		changed, fnErr := fn(data)
		if fnErr != nil {
			return fnErr
		}
		if changed {
			if writeErr := s.write(data); writeErr != nil {
				return writeErr
			}
		}

		result = data
		return nil
	})
	return result, err
}

// withLock runs fn while holding an exclusive lock on a sibling .lock file.
// The lock is skipped when the filesystem cannot provide one.
func (s *JSONStorage) withLock(fn func() error) error {
	dir := filepath.Dir(s.filePath)
	const dirPerm = 0o755
	if err := s.fs.MkdirAll(dir, os.FileMode(dirPerm)); err != nil {
		return fmt.Errorf("create registry directory: %w", err)
	}

	locker, ok := s.fs.(shared.FileLocker)
	if !ok {
		return fn()
	}

	unlock, err := locker.Lock(s.filePath + ".lock")
	if err != nil {
		return fmt.Errorf("lock registry: %w", err)
	}

	fnErr := fn()
	if unlockErr := unlock(); unlockErr != nil && fnErr == nil {
		return fmt.Errorf("unlock registry: %w", unlockErr)
	}
	return fnErr
}

// write replaces the registry file by writing a temp file and renaming it over
// the original. The temp name carries the PID so writers that do not take the
// lock, such as older binaries, never share a temp file.
func (s *JSONStorage) write(data RegistryData) error {
	// Marshal to JSON with indentation for readability
	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal registry JSON: %w", err)
	}

	// Add newline at end for better text file formatting
	jsonData = append(jsonData, '\n')

	tempFile := fmt.Sprintf("%s.%d.tmp", s.filePath, os.Getpid())
	const filePerm = 0o644
	if writeErr := s.fs.WriteFile(tempFile, jsonData, os.FileMode(filePerm)); writeErr != nil {
		return fmt.Errorf("write temp registry file: %w", writeErr)
	}

	// Rename temp file to actual file (atomic on most filesystems)
	if renameErr := s.fs.Rename(tempFile, s.filePath); renameErr != nil {
		// Try to clean up temp file
		_ = s.fs.Remove(tempFile)
		return fmt.Errorf("rename registry file: %w", renameErr)
	}

	return nil
}

// DefaultStorage creates a storage instance with the default file path.
func DefaultStorage() *JSONStorage {
	migrateRegistryIfNeeded()
	return NewJSONStorage(&shared.RealFS{}, getRegistryPath())
}
