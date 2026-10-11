package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/riddopic/cc-tools/internal/output"
	"github.com/riddopic/cc-tools/internal/shared"
	"github.com/riddopic/cc-tools/internal/skipregistry"
)

// errSkipNotPersisted reports a skip that was written but is missing when the
// registry is read back, for example because a concurrent writer dropped it.
var errSkipNotPersisted = errors.New("skip entry missing from registry after write")

// reloader is implemented by registries that cache reads and can re-read
// storage on demand.
type reloader interface {
	Reload(ctx context.Context) error
}

func newSkipCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skip",
		Short: "Configure skip settings for directories",
	}
	cmd.AddCommand(
		newSkipLintCmd(),
		newSkipTestCmd(),
		newSkipAllCmd(),
		newSkipNudgesCmd(),
		newSkipListCmd(),
		newSkipStatusCmd(),
		newSkipPruneCmd(),
	)
	return cmd
}

func newUnskipCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "unskip",
		Short: "Remove skip settings from directories",
	}
	cmd.AddCommand(
		newUnskipLintCmd(),
		newUnskipTestCmd(),
		newUnskipAllCmd(),
		newUnskipNudgesCmd(),
	)
	// Default behavior when called without subcommand: clear all skips.
	cmd.RunE = func(_ *cobra.Command, _ []string) error {
		ctx := context.Background()
		return clearSkips(ctx, newTerminal(), newSkipRegistry(), skipPrefixes(ctx))
	}
	return cmd
}

func newSkipLintCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "lint",
		Short:   "Skip linting in the current directory",
		Example: "  cc-tools skip lint",
		RunE: func(_ *cobra.Command, _ []string) error {
			return addSkip(context.Background(), newTerminal(), newSkipRegistry(), skipregistry.SkipTypeLint)
		},
	}
}

func newSkipTestCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "test",
		Short:   "Skip testing in the current directory",
		Example: "  cc-tools skip test",
		RunE: func(_ *cobra.Command, _ []string) error {
			return addSkip(context.Background(), newTerminal(), newSkipRegistry(), skipregistry.SkipTypeTest)
		},
	}
}

func newSkipAllCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "all",
		Short:   "Skip both linting and testing in the current directory",
		Example: "  cc-tools skip all",
		RunE: func(_ *cobra.Command, _ []string) error {
			return addSkip(context.Background(), newTerminal(), newSkipRegistry(), skipregistry.SkipTypeAll)
		},
	}
}

func newSkipNudgesCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "nudges",
		Short:   "Silence advisory hook nudges in the current directory",
		Long:    "Silence the drift, stop-reminder and compact nudges for sessions in this directory and below.",
		Example: "  cc-tools skip nudges",
		RunE: func(_ *cobra.Command, _ []string) error {
			return addSkip(context.Background(), newTerminal(), newSkipRegistry(), skipregistry.SkipTypeNudges)
		},
	}
}

func newSkipListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   subcmdList,
		Short: "Show all directories with skip configurations",
		RunE: func(_ *cobra.Command, _ []string) error {
			return listSkips(context.Background(), newTerminal(), newSkipRegistry())
		},
	}
}

func newSkipStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:     subcmdStatus,
		Short:   "Show skip status for the current directory",
		Example: "  cc-tools skip status",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx := context.Background()
			return showStatus(ctx, newTerminal(), newSkipRegistry(), skipPrefixes(ctx))
		},
	}
}

func newSkipPruneCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "prune",
		Short: "Remove skip entries for directories that no longer exist",
		Long: "Remove skip registry entries whose directory no longer exists, such as deleted worktrees. " +
			"Entries whose directory exists, or cannot be checked, are kept.",
		Example: "  cc-tools skip prune --dry-run\n  cc-tools skip prune",
		RunE: func(_ *cobra.Command, _ []string) error {
			return pruneSkips(context.Background(), newTerminal(), newSkipRegistry(), dryRun)
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "list entries that would be removed, without changing the registry")
	return cmd
}

// skipPrefixes returns the configured validate.skip_prefixes.
func skipPrefixes(ctx context.Context) []skipregistry.DirectoryPath {
	return configuredSkipPrefixes(loadConfigOrDefaults(ctx))
}

func newUnskipLintCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "lint",
		Short:   "Remove skip for linting in the current directory",
		Example: "  cc-tools unskip lint",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx := context.Background()
			return removeSkip(ctx, newTerminal(), newSkipRegistry(), skipregistry.SkipTypeLint, skipPrefixes(ctx))
		},
	}
}

func newUnskipTestCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "test",
		Short:   "Remove skip for testing in the current directory",
		Example: "  cc-tools unskip test",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx := context.Background()
			return removeSkip(ctx, newTerminal(), newSkipRegistry(), skipregistry.SkipTypeTest, skipPrefixes(ctx))
		},
	}
}

func newUnskipAllCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "all",
		Short:   "Remove all skips for the current directory",
		Example: "  cc-tools unskip all",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx := context.Background()
			return clearSkips(ctx, newTerminal(), newSkipRegistry(), skipPrefixes(ctx))
		},
	}
}

func newUnskipNudgesCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "nudges",
		Short:   "Restore advisory hook nudges in the current directory",
		Example: "  cc-tools unskip nudges",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx := context.Background()
			return removeSkip(ctx, newTerminal(), newSkipRegistry(), skipregistry.SkipTypeNudges, skipPrefixes(ctx))
		},
	}
}

func addSkip(
	ctx context.Context,
	out *output.Terminal,
	registry skipregistry.Registry,
	skipType skipregistry.SkipType,
) error {
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get current directory: %w", err)
	}

	if addErr := registry.AddSkip(ctx, skipregistry.DirectoryPath(dir), skipType); addErr != nil {
		return fmt.Errorf("add skip: %w", addErr)
	}

	if verifyErr := verifySkip(ctx, registry, skipregistry.DirectoryPath(dir), skipType); verifyErr != nil {
		return verifyErr
	}

	switch skipType {
	case skipregistry.SkipTypeLint:
		_ = out.Success("✓ Linting will be skipped in %s", dir)
	case skipregistry.SkipTypeTest:
		_ = out.Success("✓ Testing will be skipped in %s", dir)
	case skipregistry.SkipTypeAll:
		_ = out.Success("✓ Linting and testing will be skipped in %s", dir)
	case skipregistry.SkipTypeNudges:
		_ = out.Success("✓ Advisory nudges will be silenced in %s", dir)
	}

	return nil
}

// verifySkip re-reads the registry from storage and confirms every type that
// skipType expands to is recorded for dir, so a lost write fails the command
// instead of printing success.
func verifySkip(
	ctx context.Context,
	registry skipregistry.Registry,
	dir skipregistry.DirectoryPath,
	skipType skipregistry.SkipType,
) error {
	if r, ok := registry.(reloader); ok {
		if err := r.Reload(ctx); err != nil {
			return fmt.Errorf("verify skip: %w", err)
		}
	}

	recorded, err := registry.GetSkipTypes(ctx, dir)
	if err != nil {
		return fmt.Errorf("verify skip: %w", err)
	}

	for _, want := range skipregistry.ExpandSkipType(skipType) {
		if !slices.Contains(recorded, want) {
			return fmt.Errorf("%w: %s for %s", errSkipNotPersisted, want, dir)
		}
	}
	return nil
}

func removeSkip(
	ctx context.Context,
	out *output.Terminal,
	registry skipregistry.Registry,
	skipType skipregistry.SkipType,
	prefixes []skipregistry.DirectoryPath,
) error {
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get current directory: %w", err)
	}

	if removeErr := registry.RemoveSkip(ctx, skipregistry.DirectoryPath(dir), skipType); removeErr != nil {
		return fmt.Errorf("remove skip: %w", removeErr)
	}

	switch skipType {
	case skipregistry.SkipTypeLint:
		_ = out.Success("✓ Linting will no longer be skipped in %s", dir)
	case skipregistry.SkipTypeTest:
		_ = out.Success("✓ Testing will no longer be skipped in %s", dir)
	case skipregistry.SkipTypeNudges:
		_ = out.Success("✓ Advisory nudges will no longer be silenced in %s", dir)
	case skipregistry.SkipTypeAll:
		// This case won't occur as we expand SkipTypeAll earlier
	}

	if skipType != skipregistry.SkipTypeNudges {
		warnPrefixStillSkips(out, dir, prefixes)
	}
	return nil
}

// warnPrefixStillSkips tells the user when a skip prefix keeps lint and test
// skipped in dir after its own entry was removed. A directory entry cannot
// override a prefix; the prefix has to be removed from validate.skip_prefixes.
func warnPrefixStillSkips(out *output.Terminal, dir string, prefixes []skipregistry.DirectoryPath) {
	prefix, ok := skipregistry.MatchPrefix(skipregistry.DirectoryPath(dir), prefixes)
	if !ok {
		return
	}
	_ = out.Warning(
		"Linting and testing are still skipped by prefix %s (validate.skip_prefixes)", prefix,
	)
}

func clearSkips(
	ctx context.Context,
	out *output.Terminal,
	registry skipregistry.Registry,
	prefixes []skipregistry.DirectoryPath,
) error {
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get current directory: %w", err)
	}

	if clearErr := registry.Clear(ctx, skipregistry.DirectoryPath(dir)); clearErr != nil {
		return fmt.Errorf("clear skips: %w", clearErr)
	}

	_ = out.Success("✓ All skips removed from %s", dir)
	warnPrefixStillSkips(out, dir, prefixes)
	return nil
}

func pruneSkips(
	ctx context.Context,
	out *output.Terminal,
	registry *skipregistry.JSONRegistry,
	dryRun bool,
) error {
	removed, err := registry.Prune(ctx, skipregistry.DirExists, dryRun)
	if err != nil {
		return fmt.Errorf("prune skips: %w", err)
	}

	if len(removed) == 0 {
		_ = out.Info("No entries to prune")
		return nil
	}

	for _, path := range removed {
		_ = out.Info("  %s", path)
	}
	if dryRun {
		_ = out.Info("Would remove %d entries for directories that no longer exist", len(removed))
		return nil
	}
	_ = out.Success("✓ Removed %d entries for directories that no longer exist", len(removed))
	return nil
}

func listSkips(
	ctx context.Context,
	out *output.Terminal,
	registry skipregistry.Registry,
) error {
	entries, err := registry.ListAll(ctx)
	if err != nil {
		return fmt.Errorf("list all: %w", err)
	}

	if len(entries) == 0 {
		_ = out.Info("No directories have skip configurations")
		return nil
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Path.String() < entries[j].Path.String()
	})

	table := output.NewTable(
		[]string{"Directory", "Skip Types"},
		[]int{50, 30},
	)

	for _, entry := range entries {
		var typeStrs []string
		for _, t := range entry.Types {
			typeStrs = append(typeStrs, string(t))
		}
		table.AddRow([]string{
			entry.Path.String(),
			strings.Join(typeStrs, ", "),
		})
	}

	_ = out.Info("Skip configurations:")
	_ = out.Write(table.Render())

	return nil
}

func showStatus(
	ctx context.Context,
	out *output.Terminal,
	registry skipregistry.Registry,
	prefixes []skipregistry.DirectoryPath,
) error {
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get current directory: %w", err)
	}

	// Resolve skips exactly as the validate hook does, so status answers the
	// hook's question: entries on this directory or its ancestors up to the
	// repository root apply.
	root, err := shared.FindRepoRoot(dir, nil)
	if err != nil {
		return fmt.Errorf("find repository root: %w", err)
	}

	skips := skipregistry.Effective(
		ctx, registry, skipregistry.DirectoryPath(dir), skipregistry.DirectoryPath(root),
	)
	skips.ApplyPrefixes(skipregistry.DirectoryPath(dir), prefixes)
	if !skips.Lint.Skipped && !skips.Test.Skipped && !skips.Nudges.Skipped {
		_ = out.Info("No skips configured for %s", dir)
		return nil
	}

	table := output.NewTable(
		[]string{"Type", statusLabel},
		[]int{20, 30},
	)
	table.AddRow([]string{"Linting", decisionStatus(skips.Lint)})
	table.AddRow([]string{"Testing", decisionStatus(skips.Test)})
	table.AddRow([]string{"Nudges", decisionStatus(skips.Nudges)})

	_ = out.Info("Skip status for %s:", dir)
	_ = out.Write(table.Render())
	writeDecisionSource(out, "Linting", skips.Lint, dir, prefixes)
	writeDecisionSource(out, "Testing", skips.Test, dir, prefixes)
	writeDecisionSource(out, "Nudges", skips.Nudges, dir, prefixes)

	return nil
}

// decisionStatus returns the status label for a skip decision.
func decisionStatus(decision skipregistry.Decision) string {
	if decision.Skipped {
		return "SKIPPED"
	}
	return "Active"
}

// writeDecisionSource names the registry entry or prefix behind a skipped
// validation, so a skip inherited from a parent directory or applied by a
// configured prefix is distinguishable from one set here.
func writeDecisionSource(
	out *output.Terminal,
	label string,
	decision skipregistry.Decision,
	dir string,
	prefixes []skipregistry.DirectoryPath,
) {
	switch {
	case !decision.Skipped:
		return
	case slices.Contains(prefixes, decision.Source):
		_ = out.Info("%s: skipped by prefix %s", label, decision.Source)
	case decision.Source.String() == dir:
		_ = out.Info("%s: set on this directory", label)
	default:
		_ = out.Info("%s: inherited from %s", label, decision.Source)
	}
}
