package skipregistry_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/riddopic/cc-tools/internal/skipregistry"
)

func TestExpandPrefixes(t *testing.T) {
	tests := []struct {
		name     string
		prefixes []string
		want     []skipregistry.DirectoryPath
	}{
		{
			name:     "tilde expands to home and trailing slash is cleaned",
			prefixes: []string{"~/git/worktrees/"},
			want:     []skipregistry.DirectoryPath{"/home/me/git/worktrees"},
		},
		{
			name:     "bare tilde is home",
			prefixes: []string{"~"},
			want:     []skipregistry.DirectoryPath{"/home/me"},
		},
		{
			name:     "absolute paths pass through cleaned",
			prefixes: []string{"/tmp//scratch/./x/.."},
			want:     []skipregistry.DirectoryPath{"/tmp/scratch"},
		},
		{
			name:     "relative and empty entries are dropped",
			prefixes: []string{"worktrees", "", "~other/x"},
			want:     nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, skipregistry.ExpandPrefixes(tt.prefixes, "/home/me"))
		})
	}
}

func TestEffectiveSkips_ApplyPrefixes(t *testing.T) {
	const prefix = skipregistry.DirectoryPath("/home/me/git/worktrees")
	byPrefix := skipregistry.Decision{Skipped: true, Source: prefix}
	notSkipped := skipregistry.Decision{Skipped: false, Source: ""}
	undecided := skipregistry.EffectiveSkips{Lint: notSkipped, Test: notSkipped, Nudges: notSkipped}

	tests := []struct {
		name     string
		start    skipregistry.EffectiveSkips
		dir      skipregistry.DirectoryPath
		wantLint skipregistry.Decision
		wantTest skipregistry.Decision
	}{
		{
			name:     "directory below the prefix is skipped by it",
			start:    undecided,
			dir:      prefix + "/xfer-1330/internal/pkg",
			wantLint: byPrefix,
			wantTest: byPrefix,
		},
		{
			name:     "the prefix directory itself is skipped",
			start:    undecided,
			dir:      prefix,
			wantLint: byPrefix,
			wantTest: byPrefix,
		},
		{
			name:     "a sibling sharing the string prefix is not skipped",
			start:    undecided,
			dir:      "/home/me/git/worktrees-old/x",
			wantLint: notSkipped,
			wantTest: notSkipped,
		},
		{
			name: "a registry entry stays the reported source",
			start: skipregistry.EffectiveSkips{
				Lint:   skipregistry.Decision{Skipped: true, Source: prefix + "/a"},
				Test:   notSkipped,
				Nudges: notSkipped,
			},
			dir:      prefix + "/a",
			wantLint: skipregistry.Decision{Skipped: true, Source: prefix + "/a"},
			wantTest: byPrefix,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			skips := tt.start
			skips.ApplyPrefixes(tt.dir, []skipregistry.DirectoryPath{"/elsewhere", prefix})

			assert.Equal(t, tt.wantLint, skips.Lint, "lint decision")
			assert.Equal(t, tt.wantTest, skips.Test, "test decision")
			assert.False(t, skips.Nudges.Skipped, "prefixes never silence nudges")
		})
	}
}
