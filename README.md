# Universal Context Optimizer (v0.1 prototype)

Local-first, Go-based token-context optimization foundation. This is **not** a production-ready universal interceptor. It offers bounded reads, lossy deterministic log filtering, a minimal stdio MCP server, and an **experimental Claude Code PreToolUse hook**. Other agents can use MCP tools where supported; their native reads are not intercepted.

## Build and test

```sh
go test ./...
go build -o uco ./cmd/uco
./uco doctor --root .
./uco read --root . --start 1 --end 50 README.md
printf 'progress\nERROR: failure\nBUILD FAILED\n' | ./uco filter
./uco serve --root .
```

MCP configuration: register an stdio server with executable `uco` and arguments `serve --root /absolute/trusted/workspace`. Do not pass an untrusted repository as a source of policy configuration. This server supports JSON-RPC newline-delimited stdio messages and MCP protocol version 2024-11-05; test with your client's supported protocol before deployment.

## Claude Code experimental hook

The `uco hook --agent claude --root /absolute/workspace` command reads a Claude Code PreToolUse event from stdin. It defaults to observe mode, which never denies; use `--mode enforce` to emit a deny decision for an oversized unbounded `Read` or an oversized range on a file exceeding 350 lines. Optionally add `--audit /absolute/workspace/audit.jsonl` to record decisions without raw arguments, paths or source content. Malformed events are logged and ignored in observe mode and reported as errors in enforce mode. Configure it only after confirming the hook schema and tool names in your installed Claude Code version. It is not a redirect and it does not intercept Bash reads. Missing files inside the workspace are left to the native tool; paths failing workspace/security validation are denied in enforce mode. The hook is **not installed automatically**.

## Security limitations

- Local-only: no network or model delegation and no arbitrary shell execution.
- Blocks paths outside workspace, symlink paths and common credential filenames. Redacts simple secret assignment lines. **This is not a complete DLP or TOCTOU-safe filesystem sandbox.** A hostile process with write access to the workspace may race a file-open operation.
- Do not use this prototype to process hostile repositories or confidential data without further hardening.
- Filtering is lossy; it does not persist original logs. Retain the original command output separately. Do not rely on filtered output as sole security or debugging evidence.
- Metrics (opt-in `--metrics`) record only operation, timestamp and returned bytes, not actual model tokens. Metrics write failures are reported to stderr without failing the operation.
- No CodeGraph integration or external delegation in v0.1. Run a separately vetted CodeGraph MCP server if needed.

## Next steps

Verify hook contracts per agent, add race-resistant openat-based filesystem access, complete MCP client compatibility tests, implement raw-log retention with bounded permissions, and benchmark actual provider-reported session tokens and correctness.

## v0.2 Copilot workspace hook

Build and install an **observe-only** Copilot preToolUse hook:

```sh
go build -o uco ./cmd/uco
./uco install-hook --agent copilot --scope workspace --mode observe --root .
# Start a new Copilot agent session; review .github/hooks/uco-audit.jsonl
./uco uninstall-hook --agent copilot --scope workspace --root .
```

See `integrations/copilot/README.md`. `toolArgs` accepts both JSON objects and JSON-encoded strings. Audit records omit raw arguments, file paths and source content. The installer does not overwrite existing hook configurations. For real-world Copilot compatibility, verify the installed version's hook event contract.

## v0.2.1 regression fixes
Missing workspace files are left to native tools; observe-mode malformed Copilot events return `{}` without failing the hook. Enforce mode still reports malformed events as errors. Claude Code uses the same bounded-read policy as Copilot. MCP tool schemas omit `required` when empty. These changes do not constitute a live Copilot/Claude compatibility test.
