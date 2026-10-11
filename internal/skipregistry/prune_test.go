package skipregistry_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/riddopic/cc-tools/internal/skipregistry"
)

// existsOnly reports only the listed paths as existing.
func existsOnly(paths ...string) func(string) bool {
	return func(path string) bool {
		return slices.Contains(paths, path)
	}
}

func seededStorage() *mockStorage {
	storage := newMockStorage()
	storage.data = skipregistry.RegistryData{
		"/live":   {"lint", "test"},
		"/gone/b": {"test"},
		"/gone/a": {"lint"},
	}
	return storage
}

func TestPrune(t *testing.T) {
	ctx := context.Background()
	want := []skipregistry.DirectoryPath{"/gone/a", "/gone/b"}

	t.Run("removes entries whose directory is missing", func(t *testing.T) {
		storage := seededStorage()
		registry := skipregistry.NewRegistry(storage)

		removed, err := registry.Prune(ctx, existsOnly("/live"), false)

		require.NoError(t, err)
		assert.Equal(t, want, removed)
		assert.Equal(t, skipregistry.RegistryData{"/live": {"lint", "test"}}, storage.data)
	})

	t.Run("dry run reports without writing", func(t *testing.T) {
		storage := seededStorage()
		registry := skipregistry.NewRegistry(storage)

		removed, err := registry.Prune(ctx, existsOnly("/live"), true)

		require.NoError(t, err)
		assert.Equal(t, want, removed)
		assert.Len(t, storage.data, 3)
		assert.Zero(t, storage.saveCalls)
	})

	t.Run("nothing missing writes nothing", func(t *testing.T) {
		storage := seededStorage()
		registry := skipregistry.NewRegistry(storage)

		removed, err := registry.Prune(ctx, func(string) bool { return true }, false)

		require.NoError(t, err)
		assert.Empty(t, removed)
		assert.Zero(t, storage.saveCalls)
	})
}

func TestPruneOnWrite(t *testing.T) {
	ctx := context.Background()
	storage := seededStorage()
	registry := skipregistry.NewRegistry(storage)
	registry.PruneOnWrite(existsOnly("/live", "/new"))

	require.NoError(t, registry.AddSkip(ctx, "/new", skipregistry.SkipTypeLint))

	assert.Equal(t, skipregistry.RegistryData{
		"/live": {"lint", "test"},
		"/new":  {"lint"},
	}, storage.data)
}

func TestDirExists(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	assert.True(t, skipregistry.DirExists(dir))
	assert.True(t, skipregistry.DirExists(file), "any existing path is kept")
	assert.False(t, skipregistry.DirExists(filepath.Join(dir, "missing")))
}
