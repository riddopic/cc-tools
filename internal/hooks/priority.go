package hooks

import (
	"context"
	"fmt"
	"strings"
)

// EnvValidateLowPriority opts out of background priority for validation
// commands when set to "0", "false" or "off".
const EnvValidateLowPriority = "CC_TOOLS_HOOKS_VALIDATE_LOW_PRIORITY"

// backgroundNiceness is the nice increment used where taskpolicy is unavailable.
const backgroundNiceness = "10"

// priorityRunner starts every command under a priority-lowering prefix such as
// taskpolicy or nice. Both exec the target in place, so timeouts that kill the
// process still kill the command itself.
type priorityRunner struct {
	inner  CommandRunner
	prefix []string
}

var _ CommandRunner = (*priorityRunner)(nil)

// WithBackgroundPriority wraps runner so lint and test commands start at
// background priority, keeping many concurrent agents' validation runs from
// starving foreground work. macOS uses the taskpolicy utility clamp; other
// Unix systems use nice. The runner is returned unchanged when the opt-out
// variable is set or no priority tool is on PATH.
//
//nolint:ireturn // returns the input runner unchanged when no wrapping applies
func WithBackgroundPriority(runner CommandRunner, getenv func(string) string, goos string) CommandRunner {
	switch strings.ToLower(strings.TrimSpace(getenv(EnvValidateLowPriority))) {
	case "0", "false", "off":
		return runner
	}

	prefix := backgroundPrefix(runner, goos)
	if prefix == nil {
		return runner
	}
	return &priorityRunner{inner: runner, prefix: prefix}
}

// backgroundPrefix returns the command prefix that lowers priority on goos, or
// nil when none is available.
func backgroundPrefix(runner CommandRunner, goos string) []string {
	if goos == "windows" {
		return nil
	}
	if goos == "darwin" {
		if path, err := runner.LookPath("taskpolicy"); err == nil {
			return []string{path, "-c", "utility"}
		}
	}
	if path, err := runner.LookPath("nice"); err == nil {
		return []string{path, "-n", backgroundNiceness}
	}
	return nil
}

func (p *priorityRunner) RunContext(ctx context.Context, dir, name string, args ...string) (*CommandOutput, error) {
	wrapped := make([]string, 0, len(p.prefix)+len(args))
	wrapped = append(wrapped, p.prefix[1:]...)
	wrapped = append(wrapped, name)
	wrapped = append(wrapped, args...)

	output, err := p.inner.RunContext(ctx, dir, p.prefix[0], wrapped...)
	if err != nil {
		return output, fmt.Errorf("run %s at background priority: %w", name, err)
	}
	return output, nil
}

func (p *priorityRunner) LookPath(file string) (string, error) {
	path, err := p.inner.LookPath(file)
	if err != nil {
		return "", fmt.Errorf("look path %s: %w", file, err)
	}
	return path, nil
}
