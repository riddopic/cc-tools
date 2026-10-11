package skipregistry_test

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/riddopic/cc-tools/internal/shared"
	"github.com/riddopic/cc-tools/internal/skipregistry"
)

// TestConcurrentAddSkip_NoLostEntries simulates many cc-tools processes
// registering different directories at once. Each writer gets its own
// registry and storage, as a separate process would, so only the on-disk
// lock can serialize them.
func TestConcurrentAddSkip_NoLostEntries(t *testing.T) {
	const writers = 32
	registryPath := filepath.Join(t.TempDir(), "skip-registry.json")

	var wg sync.WaitGroup
	errs := make([]error, writers)
	for i := range writers {
		wg.Go(func() {
			storage := skipregistry.NewJSONStorage(&shared.RealFS{}, registryPath)
			registry := skipregistry.NewRegistry(storage)
			dir := skipregistry.DirectoryPath(fmt.Sprintf("/worktrees/w%02d", i))
			errs[i] = registry.AddSkip(context.Background(), dir, skipregistry.SkipTypeAll)
		})
	}
	wg.Wait()

	for i, err := range errs {
		require.NoError(t, err, "writer %d", i)
	}

	data, err := skipregistry.NewJSONStorage(&shared.RealFS{}, registryPath).Load(context.Background())
	require.NoError(t, err)
	assert.Len(t, data, writers)
}

// TestAddSkip_MergesEntriesWrittenAfterLoad checks that a registry whose cache
// was loaded earlier does not overwrite entries another process wrote since.
func TestAddSkip_MergesEntriesWrittenAfterLoad(t *testing.T) {
	ctx := context.Background()
	registryPath := filepath.Join(t.TempDir(), "skip-registry.json")

	first := skipregistry.NewRegistry(skipregistry.NewJSONStorage(&shared.RealFS{}, registryPath))
	_, err := first.ListAll(ctx) // populate the cache from the empty registry
	require.NoError(t, err)

	second := skipregistry.NewRegistry(skipregistry.NewJSONStorage(&shared.RealFS{}, registryPath))
	require.NoError(t, second.AddSkip(ctx, "/worktrees/second", skipregistry.SkipTypeAll))

	require.NoError(t, first.AddSkip(ctx, "/worktrees/first", skipregistry.SkipTypeAll))

	data, err := skipregistry.NewJSONStorage(&shared.RealFS{}, registryPath).Load(ctx)
	require.NoError(t, err)
	assert.Contains(t, data, "/worktrees/first")
	assert.Contains(t, data, "/worktrees/second")
}
