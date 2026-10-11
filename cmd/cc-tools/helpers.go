package main

import (
	"context"
	"os"

	"github.com/riddopic/cc-tools/internal/config"
	"github.com/riddopic/cc-tools/internal/debug"
	"github.com/riddopic/cc-tools/internal/mcp"
	"github.com/riddopic/cc-tools/internal/output"
	"github.com/riddopic/cc-tools/internal/skipregistry"
)

// Subcommand names and table labels shared across commands.
const (
	subcmdList   = "list"
	subcmdStatus = "status"
	statusLabel  = "Status"
)

func newTerminal() *output.Terminal {
	return output.NewTerminal(os.Stdout, os.Stderr)
}

func newSkipRegistry() *skipregistry.JSONRegistry {
	registry := skipregistry.NewRegistry(skipregistry.DefaultStorage())
	// Drop entries for deleted directories, such as removed worktrees, on
	// every write so the registry does not grow without bound.
	registry.PruneOnWrite(skipregistry.DirExists)
	return registry
}

// loadConfigOrDefaults returns the user's configuration, or the defaults when
// it cannot be read.
func loadConfigOrDefaults(ctx context.Context) *config.Values {
	cfg, err := config.NewManager().GetConfig(ctx)
	if err != nil || cfg == nil {
		return config.GetDefaultConfig()
	}
	return cfg
}

// configuredSkipPrefixes returns validate.skip_prefixes as absolute paths.
func configuredSkipPrefixes(cfg *config.Values) []skipregistry.DirectoryPath {
	home, _ := os.UserHomeDir()
	return skipregistry.ExpandPrefixes(cfg.Validate.SkipPrefixes, home)
}

func newConfigManager() *config.Manager {
	return config.NewManager()
}

func newDebugManager() *debug.Manager {
	return debug.NewManager()
}

func newMCPManager(out *output.Terminal) *mcp.Manager {
	return mcp.NewManager(out)
}
