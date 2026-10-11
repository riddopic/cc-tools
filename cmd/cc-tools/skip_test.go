//go:build testmode

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/riddopic/cc-tools/internal/output"
	"github.com/riddopic/cc-tools/internal/skipregistry"
)

// testMockStorage is a simple in-memory Storage implementation for testing.
type testMockStorage struct {
	mu   sync.Mutex
	data skipregistry.RegistryData
}

func newTestMockStorage() *testMockStorage {
	return &testMockStorage{
		mu:   sync.Mutex{},
		data: make(skipregistry.RegistryData),
	}
}

func (m *testMockStorage) Load(_ context.Context) (skipregistry.RegistryData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	dataCopy := make(skipregistry.RegistryData)
	for k, v := range m.data {
		types := make([]string, 0, len(v))
		dataCopy[k] = append(types, v...)
	}
	return dataCopy, nil
}

func (m *testMockStorage) Save(_ context.Context, data skipregistry.RegistryData) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.data = make(skipregistry.RegistryData)
	for k, v := range data {
		types := make([]string, 0, len(v))
		m.data[k] = append(types, v...)
	}
	return nil
}

func newSkipTestTerminal(t *testing.T) (*output.Terminal, *bytes.Buffer) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	out := output.NewTerminal(&stdout, &stderr)
	return out, &stdout
}

func TestAddSkip(t *testing.T) {
	tests := []struct {
		name       string
		skipType   skipregistry.SkipType
		wantSubstr string
	}{
		{
			name:       "add lint skip",
			skipType:   skipregistry.SkipTypeLint,
			wantSubstr: "Linting will be skipped",
		},
		{
			name:       "add test skip",
			skipType:   skipregistry.SkipTypeTest,
			wantSubstr: "Testing will be skipped",
		},
		{
			name:       "add all skip",
			skipType:   skipregistry.SkipTypeAll,
			wantSubstr: "Linting and testing will be skipped",
		},
		{
			name:       "add nudges skip",
			skipType:   skipregistry.SkipTypeNudges,
			wantSubstr: "Advisory nudges will be silenced",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			t.Chdir(tmpDir)

			storage := newTestMockStorage()
			registry := skipregistry.NewRegistry(storage)
			out, stdout := newSkipTestTerminal(t)
			ctx := context.Background()

			err := addSkip(ctx, out, registry, tt.skipType)
			require.NoError(t, err)
			assert.Contains(t, stdout.String(), tt.wantSubstr)
		})
	}
}

func TestRemoveSkip(t *testing.T) {
	tests := []struct {
		name       string
		addType    skipregistry.SkipType
		removeType skipregistry.SkipType
		wantSubstr string
	}{
		{
			name:       "remove lint skip",
			addType:    skipregistry.SkipTypeLint,
			removeType: skipregistry.SkipTypeLint,
			wantSubstr: "Linting will no longer be skipped",
		},
		{
			name:       "remove test skip",
			addType:    skipregistry.SkipTypeTest,
			removeType: skipregistry.SkipTypeTest,
			wantSubstr: "Testing will no longer be skipped",
		},
		{
			name:       "remove nudges skip",
			addType:    skipregistry.SkipTypeNudges,
			removeType: skipregistry.SkipTypeNudges,
			wantSubstr: "Advisory nudges will no longer be silenced",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			t.Chdir(tmpDir)

			storage := newTestMockStorage()
			registry := skipregistry.NewRegistry(storage)
			ctx := context.Background()

			// First add a skip.
			addOut, _ := newSkipTestTerminal(t)
			addErr := addSkip(ctx, addOut, registry, tt.addType)
			require.NoError(t, addErr)

			// Then remove it.
			out, stdout := newSkipTestTerminal(t)
			err := removeSkip(ctx, out, registry, tt.removeType, nil)
			require.NoError(t, err)
			assert.Contains(t, stdout.String(), tt.wantSubstr)
		})
	}
}

func TestClearSkips(t *testing.T) {
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	storage := newTestMockStorage()
	registry := skipregistry.NewRegistry(storage)
	ctx := context.Background()

	// Add some skips first.
	addOut, _ := newSkipTestTerminal(t)
	require.NoError(t, addSkip(ctx, addOut, registry, skipregistry.SkipTypeAll))

	// Clear all skips.
	out, stdout := newSkipTestTerminal(t)
	err := clearSkips(ctx, out, registry, nil)
	require.NoError(t, err)
	assert.Contains(t, stdout.String(), "All skips removed")

	// Verify the skips are gone.
	types, getErr := registry.GetSkipTypes(ctx, skipregistry.DirectoryPath(tmpDir))
	require.NoError(t, getErr)
	assert.Empty(t, types)
}

func TestListSkips(t *testing.T) {
	t.Run("empty list", func(t *testing.T) {
		storage := newTestMockStorage()
		registry := skipregistry.NewRegistry(storage)
		out, stdout := newSkipTestTerminal(t)
		ctx := context.Background()

		err := listSkips(ctx, out, registry)
		require.NoError(t, err)
		assert.Contains(t, stdout.String(), "No directories have skip configurations")
	})

	t.Run("populated list", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		storage := newTestMockStorage()
		registry := skipregistry.NewRegistry(storage)
		ctx := context.Background()

		// Add a skip entry.
		addOut, _ := newSkipTestTerminal(t)
		require.NoError(t, addSkip(ctx, addOut, registry, skipregistry.SkipTypeLint))

		out, stdout := newSkipTestTerminal(t)
		err := listSkips(ctx, out, registry)
		require.NoError(t, err)

		outputStr := stdout.String()
		assert.Contains(t, outputStr, "Skip configurations")
		assert.Contains(t, outputStr, "Directory")
		assert.Contains(t, outputStr, "lint")
	})

	t.Run("nudges entry is listed", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		registry := skipregistry.NewRegistry(newTestMockStorage())
		ctx := context.Background()

		addOut, _ := newSkipTestTerminal(t)
		require.NoError(t, addSkip(ctx, addOut, registry, skipregistry.SkipTypeNudges))

		out, stdout := newSkipTestTerminal(t)
		require.NoError(t, listSkips(ctx, out, registry))
		assert.Contains(t, stdout.String(), "nudges")
	})
}

func TestShowStatus(t *testing.T) {
	t.Run("no skips configured", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		storage := newTestMockStorage()
		registry := skipregistry.NewRegistry(storage)
		out, stdout := newSkipTestTerminal(t)
		ctx := context.Background()

		err := showStatus(ctx, out, registry, nil)
		require.NoError(t, err)
		assert.Contains(t, stdout.String(), "No skips configured")
	})

	t.Run("lint skipped", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		storage := newTestMockStorage()
		registry := skipregistry.NewRegistry(storage)
		ctx := context.Background()

		// Add lint skip.
		addOut, _ := newSkipTestTerminal(t)
		require.NoError(t, addSkip(ctx, addOut, registry, skipregistry.SkipTypeLint))

		out, stdout := newSkipTestTerminal(t)
		err := showStatus(ctx, out, registry, nil)
		require.NoError(t, err)

		outputStr := stdout.String()
		assert.Contains(t, outputStr, "SKIPPED")
		assert.Contains(t, outputStr, "Active")
		assert.Contains(t, outputStr, "Linting: set on this directory")
	})

	t.Run("nudges silenced", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)

		registry := skipregistry.NewRegistry(newTestMockStorage())
		ctx := context.Background()

		addOut, _ := newSkipTestTerminal(t)
		require.NoError(t, addSkip(ctx, addOut, registry, skipregistry.SkipTypeNudges))

		out, stdout := newSkipTestTerminal(t)
		require.NoError(t, showStatus(ctx, out, registry, nil))

		outputStr := stdout.String()
		assert.NotContains(t, outputStr, "No skips configured")
		assert.Contains(t, outputStr, "Nudges")
		assert.Contains(t, outputStr, "Nudges: set on this directory")
	})

	t.Run("skip at repo root is inherited by a nested directory", func(t *testing.T) {
		root := t.TempDir()
		// A worktree's .git is a file pointing at the main repository, not a directory.
		require.NoError(t, os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /elsewhere\n"), 0o600))
		nested := filepath.Join(root, "src", "pkg")
		require.NoError(t, os.MkdirAll(nested, 0o750))

		registry := skipregistry.NewRegistry(newTestMockStorage())
		ctx := context.Background()

		t.Chdir(root)
		rootDir, err := os.Getwd()
		require.NoError(t, err)
		addOut, _ := newSkipTestTerminal(t)
		require.NoError(t, addSkip(ctx, addOut, registry, skipregistry.SkipTypeAll))

		t.Chdir(nested)
		out, stdout := newSkipTestTerminal(t)
		require.NoError(t, showStatus(ctx, out, registry, nil))

		outputStr := stdout.String()
		assert.NotContains(t, outputStr, "No skips configured")
		assert.Regexp(t, `Linting\s+│ SKIPPED`, outputStr)
		assert.Regexp(t, `Testing\s+│ SKIPPED`, outputStr)
		assert.Regexp(t, `Nudges\s+│ Active`, outputStr, "skip all leaves nudges on")
		assert.Contains(t, outputStr, "Linting: inherited from "+rootDir)
		assert.Contains(t, outputStr, "Testing: inherited from "+rootDir)
	})
}

// Command-execution tests exercise the Cobra RunE wrappers to cover
// the newTerminal → newSkipRegistry → handler delegation path.

func setupSkipEnv(t *testing.T) {
	t.Helper()
	tmpDir := t.TempDir()
	t.Chdir(tmpDir)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func TestSkipLintCmd(t *testing.T) {
	setupSkipEnv(t)
	cmd := newSkipLintCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

func TestSkipTestCmd(t *testing.T) {
	setupSkipEnv(t)
	cmd := newSkipTestCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

func TestSkipAllCmd(t *testing.T) {
	setupSkipEnv(t)
	cmd := newSkipAllCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

func TestSkipNudgesCmd(t *testing.T) {
	setupSkipEnv(t)
	cmd := newSkipNudgesCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

func TestUnskipNudgesCmd(t *testing.T) {
	setupSkipEnv(t)
	addCmd := newSkipNudgesCmd()
	require.NoError(t, addCmd.RunE(addCmd, nil))

	cmd := newUnskipNudgesCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

func TestSkipCmd_RegistersNudges(t *testing.T) {
	for _, parent := range []*cobra.Command{newSkipCmd(), newUnskipCmd()} {
		sub, _, err := parent.Find([]string{"nudges"})
		require.NoError(t, err, parent.Use)
		assert.Equal(t, "nudges", sub.Name(), parent.Use)
	}
}

func TestSkipListCmd(t *testing.T) {
	setupSkipEnv(t)
	cmd := newSkipListCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

func TestSkipStatusCmd(t *testing.T) {
	setupSkipEnv(t)
	cmd := newSkipStatusCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

func TestUnskipLintCmd(t *testing.T) {
	setupSkipEnv(t)
	// Add a skip first so unskip has something to remove.
	addCmd := newSkipLintCmd()
	require.NoError(t, addCmd.RunE(addCmd, nil))

	cmd := newUnskipLintCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

func TestUnskipTestCmd(t *testing.T) {
	setupSkipEnv(t)
	addCmd := newSkipTestCmd()
	require.NoError(t, addCmd.RunE(addCmd, nil))

	cmd := newUnskipTestCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

func TestUnskipAllCmd(t *testing.T) {
	setupSkipEnv(t)
	cmd := newUnskipAllCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

func TestUnskipCmd_Default(t *testing.T) {
	setupSkipEnv(t)
	cmd := newUnskipCmd()
	require.NoError(t, cmd.RunE(cmd, nil))
}

// lossyStorage accepts every save but never persists it, the way a write lost
// to a concurrent writer looks to the process that made it.
type lossyStorage struct{}

func (lossyStorage) Load(_ context.Context) (skipregistry.RegistryData, error) {
	return make(skipregistry.RegistryData), nil
}

func (lossyStorage) Save(_ context.Context, _ skipregistry.RegistryData) error {
	return nil
}

func TestAddSkip_FailsWhenEntryNotPersisted(t *testing.T) {
	t.Chdir(t.TempDir())

	registry := skipregistry.NewRegistry(lossyStorage{})
	out, stdout := newSkipTestTerminal(t)

	err := addSkip(context.Background(), out, registry, skipregistry.SkipTypeAll)

	require.ErrorIs(t, err, errSkipNotPersisted)
	assert.NotContains(t, stdout.String(), "will be skipped")
}

// prefixAboveCwd returns the parent of the current directory, resolved the way
// os.Getwd reports it, for use as a skip prefix.
func prefixAboveCwd(t *testing.T) skipregistry.DirectoryPath {
	t.Helper()
	cwd, err := os.Getwd()
	require.NoError(t, err)
	return skipregistry.DirectoryPath(filepath.Dir(cwd))
}

func TestShowStatus_SkippedByPrefix(t *testing.T) {
	t.Chdir(t.TempDir())
	prefix := prefixAboveCwd(t)
	registry := skipregistry.NewRegistry(newTestMockStorage())
	out, stdout := newSkipTestTerminal(t)

	require.NoError(t, showStatus(context.Background(), out, registry, []skipregistry.DirectoryPath{prefix}))

	outputStr := stdout.String()
	assert.Regexp(t, `Linting\s+│ SKIPPED`, outputStr)
	assert.Regexp(t, `Testing\s+│ SKIPPED`, outputStr)
	assert.Regexp(t, `Nudges\s+│ Active`, outputStr)
	assert.Contains(t, outputStr, "Linting: skipped by prefix "+prefix.String())
	assert.Contains(t, outputStr, "Testing: skipped by prefix "+prefix.String())
}

func TestUnskip_WarnsWhenPrefixStillApplies(t *testing.T) {
	t.Chdir(t.TempDir())
	prefixes := []skipregistry.DirectoryPath{prefixAboveCwd(t)}
	registry := skipregistry.NewRegistry(newTestMockStorage())
	ctx := context.Background()

	addOut, _ := newSkipTestTerminal(t)
	require.NoError(t, addSkip(ctx, addOut, registry, skipregistry.SkipTypeAll))

	out, stdout := newSkipTestTerminal(t)
	require.NoError(t, clearSkips(ctx, out, registry, prefixes))
	assert.Contains(t, stdout.String(), "still skipped by prefix "+prefixes[0].String())

	out, stdout = newSkipTestTerminal(t)
	require.NoError(t, removeSkip(ctx, out, registry, skipregistry.SkipTypeLint, prefixes))
	assert.Contains(t, stdout.String(), "still skipped by prefix")

	out, stdout = newSkipTestTerminal(t)
	require.NoError(t, removeSkip(ctx, out, registry, skipregistry.SkipTypeNudges, prefixes))
	assert.NotContains(t, stdout.String(), "still skipped by prefix", "prefixes do not cover nudges")
}

func TestPruneSkips(t *testing.T) {
	ctx := context.Background()
	live := t.TempDir()
	gone := filepath.Join(t.TempDir(), "deleted-worktree")

	storage := newTestMockStorage()
	storage.data = skipregistry.RegistryData{live: {"lint"}, gone: {"lint", "test"}}
	registry := skipregistry.NewRegistry(storage)

	out, stdout := newSkipTestTerminal(t)
	require.NoError(t, pruneSkips(ctx, out, registry, true))
	assert.Contains(t, stdout.String(), gone)
	assert.Contains(t, stdout.String(), "Would remove 1")
	assert.Len(t, storage.data, 2, "dry run leaves the registry alone")

	out, stdout = newSkipTestTerminal(t)
	require.NoError(t, pruneSkips(ctx, out, registry, false))
	assert.Contains(t, stdout.String(), "Removed 1")
	assert.Equal(t, skipregistry.RegistryData{live: {"lint"}}, storage.data)

	out, stdout = newSkipTestTerminal(t)
	require.NoError(t, pruneSkips(ctx, out, registry, false))
	assert.Contains(t, stdout.String(), "No entries to prune")
}
