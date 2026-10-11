package config_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/riddopic/cc-tools/internal/config"
)

func TestValidateEnabled(t *testing.T) {
	ctx := context.Background()
	const key = "validate.enabled"

	t.Run("defaults to true", func(t *testing.T) {
		m := config.NewManagerWithPath(filepath.Join(t.TempDir(), "config.json"))
		cfg, err := m.GetConfig(ctx)
		require.NoError(t, err)
		assert.True(t, cfg.Validate.Enabled)
		assert.Equal(t, "true", config.ExportGetDefaultValue(config.ExportGetDefaultConfig(), key))
	})

	t.Run("set persists and reset restores", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "config.json")
		m := config.NewManagerWithPath(configPath)
		require.NoError(t, m.Set(ctx, key, "false"))

		cfg, err := config.NewManagerWithPath(configPath).GetConfig(ctx)
		require.NoError(t, err)
		assert.False(t, cfg.Validate.Enabled)

		require.NoError(t, m.Reset(ctx, key))
		value, found, err := m.GetValue(ctx, key)
		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, "true", value)
	})

	t.Run("set rejects non-boolean", func(t *testing.T) {
		m := config.NewManagerWithPath(filepath.Join(t.TempDir(), "config.json"))
		require.Error(t, m.Set(ctx, key, "sometimes"))
	})

	t.Run("converted from map", func(t *testing.T) {
		m := config.NewManager()
		config.ManagerConvertFromMap(m, map[string]any{
			"validate": map[string]any{"enabled": false},
		})
		value, _, err := m.GetValue(ctx, key)
		require.NoError(t, err)
		assert.Equal(t, "false", value)
	})

	t.Run("listed in all keys", func(t *testing.T) {
		assert.Contains(t, config.ExportAllKeys(), key)
	})
}

func TestValidateSkipPrefixes(t *testing.T) {
	ctx := context.Background()
	const key = "validate.skip_prefixes"

	t.Run("defaults to empty", func(t *testing.T) {
		m := config.NewManagerWithPath(filepath.Join(t.TempDir(), "config.json"))
		cfg, err := m.GetConfig(ctx)
		require.NoError(t, err)
		assert.Empty(t, cfg.Validate.SkipPrefixes)
		assert.Empty(t, config.ExportGetDefaultValue(config.ExportGetDefaultConfig(), key))
	})

	t.Run("set takes a comma-separated list", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "config.json")
		m := config.NewManagerWithPath(configPath)
		require.NoError(t, m.Set(ctx, key, " ~/git/worktrees/ , /tmp/scratch,,"))

		cfg, err := config.NewManagerWithPath(configPath).GetConfig(ctx)
		require.NoError(t, err)
		assert.Equal(t, []string{"~/git/worktrees/", "/tmp/scratch"}, cfg.Validate.SkipPrefixes)

		value, found, err := m.GetValue(ctx, key)
		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, "~/git/worktrees/,/tmp/scratch", value)
	})

	t.Run("empty value clears and reset restores", func(t *testing.T) {
		m := config.NewManagerWithPath(filepath.Join(t.TempDir(), "config.json"))
		require.NoError(t, m.Set(ctx, key, "/a"))
		require.NoError(t, m.Set(ctx, key, ""))
		cfg, err := m.GetConfig(ctx)
		require.NoError(t, err)
		assert.Empty(t, cfg.Validate.SkipPrefixes)

		require.NoError(t, m.Set(ctx, key, "/b"))
		require.NoError(t, m.Reset(ctx, key))
		value, _, err := m.GetValue(ctx, key)
		require.NoError(t, err)
		assert.Empty(t, value)
	})

	t.Run("converted from map", func(t *testing.T) {
		m := config.NewManager()
		config.ManagerConvertFromMap(m, map[string]any{
			"validate": map[string]any{"skip_prefixes": []any{"/a", 3, "/b"}},
		})
		value, _, err := m.GetValue(ctx, key)
		require.NoError(t, err)
		assert.Equal(t, "/a,/b", value)
	})

	t.Run("listed in all keys", func(t *testing.T) {
		assert.Contains(t, config.ExportAllKeys(), key)
	})
}
