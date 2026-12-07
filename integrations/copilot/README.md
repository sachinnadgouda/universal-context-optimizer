# GitHub Copilot hook (v0.2)

Build `uco` and run `./uco install-hook --agent copilot --scope workspace --mode observe --root /absolute/workspace`.
This writes `.github/hooks/uco.json` and refuses to overwrite an existing file.
Open a new Copilot agent session in the trusted workspace. The hook reads camelCase `toolName` and `toolArgs` (object or JSON-encoded string). Observe mode always emits `{}`; JSONL audit entries at `.github/hooks/uco-audit.jsonl` record the tool name, decision, range flag and line count, **not raw arguments, paths or source content**. Add `uco-audit.jsonl` to `.gitignore`.

To enforce, uninstall and reinstall with `--mode enforce` after reviewing real tool names. Enforcement only recognizes `view`, `read`, `read_file`, `readfile`; other tools, including shell commands, are not intercepted. Verify compatibility with your Copilot version and hook enablement settings. The hook's enforcement decisions are advisory to the harness and may vary by version. For a live test, use a >350-line non-sensitive file.

Uninstall: `./uco uninstall-hook --agent copilot --scope workspace --root /absolute/workspace`.

Limitations: hook path validation is not race-safe; the repository hook configuration itself is executable configuration and should be reviewed before trusting a cloned repo. This prototype does not block Bash reads, and observe-only mode does not enforce security. No automatic MCP redirection is provided.
