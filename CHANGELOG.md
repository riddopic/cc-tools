# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com),
and this project adheres to [Semantic Versioning](https://semver.org).

## [Unreleased]

## [0.1.15] - 2026-12-23

### Fixed

- `cc-tools validate` no longer runs a directory as a script. A folder such as `scripts/tests` was picked as the test command, because directories carry the executable bits, and failed with `Permission denied`. Discovery now skips directories under `scripts/` and moves on to the next candidate name, then to language-specific commands

## [0.1.14] - 2026-10-11

### Added

- `validate.skip_prefixes` config key: a list of directories under which `cc-tools validate` skips lint and test, with no per-directory `skip` entry. Set it as a comma-separated list, such as `cc-tools config set validate.skip_prefixes "~/git/worktrees/"`; a leading `~` means your home directory. A prefix covers the directory and everything below it, matched by path segment. `skip status` reports these as `skipped by prefix <dir>`. A directory's own `unskip` cannot override a prefix, so `unskip` warns when a prefix still applies
- An off switch for validation: the `validate.enabled` config key (default `true`) and the `CC_TOOLS_HOOKS_VALIDATE` environment variable, which takes precedence (`0`/`false`/`off` disables, `1`/`true`/`on` enables). When off, `cc-tools validate` exits 0 without reading its input or running anything
- `cc-tools skip prune [--dry-run]` removes skip registry entries whose directory no longer exists, such as deleted worktrees. Every `skip` and `unskip` write now prunes the same way, under the registry lock, so the registry no longer grows without bound. An entry is removed only when its directory is definitely missing

### Other

- Documented skip prefixes, the validate switch and `skip prune` in the README, configuration, CLI and hooks references

## [0.1.13] - 2026-10-11

### Changed

- Lint and test commands started by `cc-tools validate` now run at background priority: under `taskpolicy -c utility` on macOS and `nice -n 10` on other Unix systems. When many agents validate at once, their test runs no longer compete with foreground work at full priority. Set `CC_TOOLS_HOOKS_VALIDATE_LOW_PRIORITY=0` (or `false`/`off`) to opt out. Commands run at normal priority when neither tool is on `PATH`

### Fixed

- Skip registrations could be lost when several `cc-tools` processes wrote the skip registry at once. A `skip all` could print success and exit 0 while leaving no entry, so the validate hook kept running tests in that directory. Registry writes now hold an exclusive lock on `skip-registry.json.lock`, re-read the file under the lock, merge the change, and replace the file through a per-process temp file
- The `skip` subcommands now read the registry back after writing and exit non-zero if the requested entry is missing, instead of reporting success

## [0.1.12] - 2026-10-06

### Added

- Stale per-session state files are now pruned. The drift, stop-reminder and compact handlers write one file per session under `~/.cache/cc-tools` and never removed them. At most once a day, session start now deletes those files when they are older than `state.max_age_days` (new key, default 7). The current session's files, symlinks and any other files are left alone
- Unattended mode. The drift warning, stop reminder and `/compact` suggestion are silenced when `CC_TOOLS_UNATTENDED` or `AMS_UNATTENDED` is `1` or `true`, when the hook payload carries `agent_id` or `agent_type` (a subagent), or when `cc-tools skip nudges` covers the session's directory. The handlers still run, so counters and the drift eval log keep working. Blocking and validating hooks are unaffected
- `cc-tools skip nudges` and `cc-tools unskip nudges`, with nudges shown in `skip list` and `skip status`. `skip all` still covers lint and test only
- `agent_id` and `agent_type` fields on the parsed hook input

### Changed

- The `/compact` suggestion is now based on context size instead of tool-call count. cc-tools reads the token usage of the latest main-session assistant turn from the transcript and suggests `/compact` once when it reaches `compact.context_tokens` (default 150,000). The suggestion re-arms after the context drops below the threshold, such as after a compaction. Tool calls made by subagents no longer count against the parent session. Previously a long session was nudged every 25 tool calls regardless of how full its context was
- The `compact.threshold` and `compact.reminder_interval` keys have been removed in favor of `compact.context_tokens`. Existing config files that still contain them load without error; the old values are ignored

### Fixed

- The stop-reminder wrap-up warning fired on every response once the session reached `stop_reminder.warn_at`. It now fires at `warn_at`, then every `warn_at` responses (50, 100, 150, … by default), states the actual response count, and no longer hides the rotating interval reminders between warnings
- Drift detection ignores prompts that Claude Code submits on your behalf: `<task-notification>`, `<system-reminder>`-only and `[SYSTEM NOTIFICATION` text, `/loop` wake-ups, and `<<autonomous-loop` prompts. Before this, one of them could become the session's intent baseline, after which every real prompt warned of drift. Sessions whose stored intent is injected text now re-baseline on the next real prompt

### Other

- The package manager handler tests no longer fail when `PREFERRED_PACKAGE_MANAGER` is exported in the shell that runs them

## [0.1.11] - 2026-09-29

### Changed

- Hook output now follows the Claude Code hooks protocol. Context for Claude is sent as `hookSpecificOutput.additionalContext` and messages for you as `systemMessage`. Before this, the compact, stop-reminder, drift and pre-commit messages went to stderr with exit code 0, which Claude Code writes only to its debug log, so neither you nor Claude ever saw them. Compact, stop and drift reminders now show up in your transcript without using Claude's context; the pre-commit reminder now reaches Claude before `git commit`
- When several handlers answer the same event, all of their output is merged. Previously only the first handler's output was kept
- `cc-tools validate` no longer tells Claude "Validations pass" after every edit, which it also said when no lint or test command was found. On failure it now includes the failing command's output (ANSI codes removed, first 20 and last 40 lines, at most 3,000 characters) so Claude can fix the problem without rerunning the command
- The package-manager handler appends `export PREFERRED_PACKAGE_MANAGER=…` to `$CLAUDE_ENV_FILE`, the file Claude Code sources before each Bash command. It no longer creates `.claude/.env` in the working directory, a file nothing read

### Removed

- The SessionStart injection of the `using-superpowers` skill. The skill is still available through Claude Code's normal skill listing
- The unused `hookcmd.Dispatch`/`RunHandlers` dispatcher and the ANSI `output.HookFormatter`

### Fixed

- The previous-session context never worked: SessionEnd always saved an empty summary, and the transcript parser looked for record types real transcripts don't use. Sessions now record their working directory and a short summary (the opening request and up to five modified files, at most 400 characters). A fresh session start or `/clear` only injects the summary of the latest session from the same project; resume, fork and compaction inject nothing
- The session store read Claude Code's own `<pid>.json` files in `~/.claude/sessions` as sessions. Because those names sort after dated ones, one of them was returned as the most recent session

## [0.1.10] - 2026-09-22

### Added

- `drift.log_evals` appends every scored prompt to `drift-evals.jsonl`: the intent it was judged against, both keyword sets, the computed overlap, the threshold, and whether it warned. Enough to hand-label a row without re-running anything, so the detector's false-positive rate can finally be measured. Off by default, since it writes prompt text to disk. It reuses the observation `Observer`, so rotation, `0600`, and the `.disabled` kill switch all apply, and it writes to its own file so the stream the learning prompts consume is unchanged

### Fixed

- Drift detection derived its keyword set from the first *sentence* of the opening prompt, so "I want to refactor this. The auth middleware needs work." reduced to the single keyword `refactor` and warned on nearly every prompt from the seventh onward. Keywords now come from a bounded window over the whole opening prompt; the displayed intent is still the first sentence
- Repeating one on-topic word could mask an otherwise unrelated prompt, because overlap divided by the raw prompt keyword count instead of the distinct count
- An opening prompt yielding fewer than three keywords now suppresses the warning entirely. A terse opener carries too little signal to tell a new topic from new wording, and warning every remaining turn is noise
- `validate` discovers lint and test commands named `check`, `verify`, `validate`, `ci`, or `tests`, not only the literal `lint` and `test`. A project whose Makefile defined just `check` had no command discovered at all and silently skipped validation. The lint and test candidate lists are disjoint, so a single generic target is never discovered as both and run twice in parallel

### Other

- Makefile, Taskfile, and justfile discovery share one `checkBuildfile` helper instead of three near-identical copies
- graft code-graph tooling and serena project configuration
- 1354 tests with race detector coverage

## [0.1.9] - 2026-09-15

### Added

- `skip status` reports the effective skip decision for the current directory, including skips inherited from a parent up to the repository root, and names the source: `set on this directory` or `inherited from <path>`. It shares one resolver with the validate hook, so the two always agree
- Stored `all` skip entries skip both lint and test in the validate hook, matching `skip status`

### Other

- Worktree roots whose `.git` is a file are covered by tests
- 1332 tests with race detector coverage

## [0.1.8] - 2026-09-15

### Fixed

- `validate` resolves commands from the repository root (nearest `.git`), so an edit inside a nested package with its own `pyproject.toml` runs the repository's lint and test targets instead of the bare `ruff`/`pytest` on PATH
- A nested Python directory runs ruff, flake8, pylint, or pytest only when it declares that tool's own config
- Blocking messages give the working directory for both the lint and the test command
- Skip registry entries apply to the edited file's directory and every ancestor up to the repository root, so `cc-tools skip` at a worktree root covers nested packages
- `task install` removes the installed binary before copying, avoiding a macOS code-signature kill (exit 137) that made every hook fail with no output

### Changed

- Brainstorming session directories restructured and spec review simplified
- Writing-skills guidance expanded, and plan review replaced with self-review

### Other

- Resolved goconst and modernize lint findings
- using-superpowers skill documents Copilot CLI and Gemini CLI tool mappings and the Codex `multi_agent` flag
- 1321 tests with race detector coverage

## [0.1.7] - 2026-03-19

### Fixed

- Remaining lint warnings in brainstorming server (template literals, unused catch params)
- Renamed server.js to server.cjs to explicitly mark CommonJS module format
- Inconsistent script path in visual-companion.md Codex section

### Changed

- Writing-plans skill offers execution choice (subagent-driven vs inline) instead of forcing subagent-driven
- Windows/MSYS2 owner-PID monitoring skipped (Node.js can't see MSYS2 PIDs; idle timeout prevents orphans)

### Other

- 1296 tests with race detector coverage

## [0.1.6] - 2026-03-17

### Fixed

- Lint warnings in brainstorming server and helper scripts (string concatenation → template literals, unused catch/callback parameters)

### Changed

- Shell scripts use portable shebang (`#!/usr/bin/env bash`) instead of hardcoded path
- Windows/Git Bash auto-foreground detection in start-server.sh (OSTYPE/MSYSTEM)
- Graceful shutdown with SIGKILL escalation in stop-server.sh
- Spec and plan review loops reduced from 5 to 3 max iterations before surfacing to human
- Plan review switched from chunk-based to whole-document review
- Reviewer prompts calibrated to only flag implementation-blocking issues
- Visual companion CSS class documentation expanded with inline code examples

### Other

- 1296 tests with race detector coverage

## [0.1.5] - 2026-03-13

### Changed

- Brainstorming visual companion server migrated from Express to zero-dependency stdlib Node.js with RFC 6455 WebSocket, file watching with debounce, 30-min idle timeout, and owner PID lifecycle
- Deleted orphaned npm artifacts (package.json, package-lock.json, node_modules) no longer needed by stdlib server
- Trimmed visual-companion.md (278→203 lines) replacing verbose CSS reference with summary pointing to frame-template.html
- Trimmed subagent-driven-development skill (293→203 lines) condensing example workflow and merging advantages/cost sections

### Other

- Skills updated with review loop refinements and platform adaptation notes
- 1296 tests with race detector coverage

## [0.1.4] - 2026-03-12

### Added

- Browser-based visual companion for brainstorming sessions with Express/WebSocket server, content fragment templating, and interactive option selection
- Spec-document-reviewer prompt for automated design spec quality checks
- Plan-document-reviewer prompt for implementation plan quality checks
- Platform adaptation references for Codex tool equivalents

### Fixed

- Gosec G703 path traversal warnings in debug config and skip registry migration paths
- Stale nolint directives removed from main.go and ntfy.go
- WebSocket server crash on malformed JSON messages (now logs and continues)
- Missing template file at server startup now exits with clear error instead of stack trace
- Redundant `require()` calls removed from visual companion server
- Script path references in brainstorming skill resolved to `.claude/skills/` prefix
- Auto `npm install` in start-server.sh prevents cryptic failures when dependencies are missing

### Changed

- Brainstorming skill enhanced with visual companion, spec review loop, and commit type guidance
- Subagent-driven-development skill updated with review loop patterns and implementer status codes
- Test nil-checks refactored to use `require.NotNil` for consistency

### Other

- Gitignore updated to exclude brainstorming visual companion node_modules
- ULTRATHINK keyword added to deep thinking commands
- Reviewing-with-codex made user-invocable; duplicate codex-review skill removed
- 1296 tests with race detector coverage

## [0.1.3] - 2026-02-24

### Added

- Confidence decay evaluation primitives with NaN guard and weekly rate calculation
- Decay integration into instinct status, export, evolve, and import workflows

### Fixed

- Session `Store.Save()` now validates IDs to prevent path traversal (matching `Load()` hardening)
- Instinct CLI runtime config loaded via manager instead of bypassing config pipeline
- NaN guard in confidence clamping prevents invalid floating-point propagation
- Lock manager uses dependency tempdir abstraction instead of hardcoded `/tmp`
- Debug path hashing normalizes paths before hashing and uses OS temp directory
- Evolve tie-breaking made deterministic with stable stdlib sort
- Command runner reads stdout and stderr concurrently to prevent pipe deadlock
- `ClassifyImport` differentiates `ErrNotFound` from operational errors
- Instinct store validates IDs in Get and Delete paths (closing traversal gap)
- Handler registry dispatch wrapped with panic recovery for resilience
- Session store `Load` hardened against glob pattern injection
- Drift, stop, and compact handlers use safe session keys for state file paths
- Filesystem-safe session key helper prevents path traversal via session ID injection
- AFPlayer bounded with 30-second timeout via context cancellation
- AppleScript escaping hardens desktop notifications against injection attacks
- ntfy HTTP client configured with 30-second timeout to prevent indefinite hangs

### Changed

- Typed `SessionID` wrapper replaces raw strings in hook input and handler paths
- Safe ID pattern tightened from `^[a-zA-Z0-9._-]+$` to `^[a-zA-Z0-9-]+$`

### Other

- Documentation updated to clarify import persists decayed confidence values
- Instincts and configuration docs updated for active decay behavior
- Excluded ireturn linter from test files
- 1296 tests with race detector coverage

## [0.1.2] - 2026-02-24

### Added

- Instinct command group (`cc-tools instinct`) with status, export, import, and evolve subcommands
- File-based instinct store with list, get, save, and delete operations
- Confidence scoring and decay for instincts
- Instinct types and YAML frontmatter parser
- YAML and JSON instinct export formats
- Instinct configuration keys and defaults
- Import, Evolve, and Export functions in instinct package
- ToolOutput and Error fields in observe events, passed through ObserveHandler
- Skill-audit infrastructure for evidence-based skill quality evaluation

### Fixed

- Stale skill references across commands and skills updated to current names

### Changed

- Consolidated skills and updated loading policy based on SkillsBench research
- Trimmed CLAUDE.md and rules based on AGENTS.md research findings
- Trimmed 15 skills from Comprehensive to Detailed/Compact format
- Merged coding-philosophy and review-verification-protocol into parent skills
- Simplified instinct command by delegating to internal/instinct package
- Rewrote codex-review skill addressing 24 review findings
- Updated instinct commands to use `cc-tools instinct` instead of Python/Bash scripts
- Removed redundant observe.sh hooks from settings.json
- Removed obsolete Python/Bash instinct scripts
- Removed obsolete PRP workflow commands

### Other

- Diataxis-structured documentation added with updated README
- Skill lifecycle checklist from audit learnings
- Instinct migration design and implementation plan
- Updated spellcheck dictionary and test alignment
- 1210 tests with race detector coverage

## [0.1.1] - 2026-02-23

### Added

- Drift detection handler for UserPromptSubmit events — tracks session intent from the first prompt, extracts keywords, and warns when subsequent prompts diverge below the configured overlap threshold
- Stop reminder handler for Stop events — counts responses per session and emits rotating reminders at configurable intervals with a strong wrap-up warning
- Six new configuration keys: `drift.enabled`, `drift.min_edits`, `drift.threshold`, `stop_reminder.enabled`, `stop_reminder.interval`, `stop_reminder.warn_at`
- `learn-eval` command for extracting reusable patterns with self-evaluation and location-aware saving
- `search-first` skill for research-before-coding workflows
- `function-analyzer` agent for security audit deep code analysis

### Fixed

- Hook integration JSON example in README now uses correct nested format matching the Claude Code settings schema
- Stop event in project settings now dispatches through cc-tools hook alongside existing evaluate-session script

### Changed

- Removed dead code from internal/shared/colors.go

### Other

- Raised cmd/cc-tools test coverage from 49.7% to 78.8%
- 1108 tests with race detector coverage
- Removed 19 stale plan and audit documents
- Updated skill cross-references for search-first and function-analyzer

## [0.1.0] - 2026-02-18

Initial release of cc-tools, a CLI companion for Claude Code.

### Added

- Hook dispatch system with handler registry routing all Claude Code hook events
- Parallel lint and test validation via `validate` command with cooldown locks
- Notification backends: audio playback, macOS desktop alerts, ntfy push notifications with quiet hours
- Session tracking with metadata storage, aliases, and search
- Tool use observation logging to filesystem with rotation
- Context compaction suggestions and log tracking
- MCP server enable/disable management
- Per-directory skip configuration for lint, test, or both
- Package manager detection (npm, pnpm, bun, yarn) with config override
- Styled terminal output via charmbracelet/lipgloss
- Cobra CLI with subcommands: hook, validate, session, config, skip, unskip, mcp, debug, version
- Build-time version stamping via ldflags from git describe
- `/release` slash command for version management

### Fixed

- Gosec false positives for CLI taint analysis
- Directory traversal rejection in skip command paths
- Temp file cleanup in debug logging
- Process existence check using syscall.Signal(0)

### Changed

- Migrated all hook scripts from JS/Python/Bash to unified Go binary
- Consolidated configuration to ~/.config/cc-tools/config.json
- Unified filesystem interfaces into shared package (HooksFS, RegistryFS, FS)

### Other

- 1001 tests with race detector coverage
- 8 hook parity test suites validating handler behavior
- Comprehensive linting with 60+ golangci-lint rules
- Mockery v3.5 mock generation for all interfaces
- Architecture design docs and implementation plans

[Unreleased]: https://github.com/riddopic/cc-tools/compare/v0.1.15...HEAD
[0.1.15]: https://github.com/riddopic/cc-tools/compare/v0.1.14...v0.1.15
[0.1.14]: https://github.com/riddopic/cc-tools/compare/v0.1.13...v0.1.14
[0.1.13]: https://github.com/riddopic/cc-tools/compare/v0.1.12...v0.1.13
[0.1.12]: https://github.com/riddopic/cc-tools/compare/v0.1.11...v0.1.12
[0.1.11]: https://github.com/riddopic/cc-tools/compare/v0.1.10...v0.1.11
[0.1.10]: https://github.com/riddopic/cc-tools/compare/v0.1.9...v0.1.10
[0.1.9]: https://github.com/riddopic/cc-tools/compare/v0.1.8...v0.1.9
[0.1.8]: https://github.com/riddopic/cc-tools/compare/v0.1.7...v0.1.8
[0.1.7]: https://github.com/riddopic/cc-tools/compare/v0.1.6...v0.1.7
[0.1.6]: https://github.com/riddopic/cc-tools/compare/v0.1.5...v0.1.6
[0.1.5]: https://github.com/riddopic/cc-tools/compare/v0.1.4...v0.1.5
[0.1.4]: https://github.com/riddopic/cc-tools/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/riddopic/cc-tools/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/riddopic/cc-tools/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/riddopic/cc-tools/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/riddopic/cc-tools/commits/v0.1.0
