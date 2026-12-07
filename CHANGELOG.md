# Changelog

## 0.1.0
- Added Go CLI, bounded source reading, deterministic log filtering, minimal MCP stdio interface.
- Added experimental Claude Code hook decision and security-oriented path checks.
- Added local JSONL metrics, unit tests and portable skill.
- Deferred Copilot/Codex/Cursor hooks, CodeGraph adapters and external model delegation.

## 0.2.0
- Added Copilot camelCase preToolUse parser supporting object and string-encoded toolArgs.
- Added observe/enforce hook modes, bounded-read policy, local privacy-minimized JSONL audit.
- Added workspace-scoped install/uninstall commands, fixtures and unit tests.
- Preserved existing CLI, Claude experimental hook and MCP tools.

## v0.2.1 - Regression fixes
- Pass through missing workspace files rather than falsely denying reads.
- Return a successful no-decision response for malformed Copilot events in observe mode; retain errors in enforce mode.
- Omit empty MCP inputSchema.required and report MCP server version 0.2.0.
- Route Claude Code read decisions through the shared hooks.Evaluate policy, including bounded read limits.
- Add missing-file and malformed-event regression tests.
