package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func Install(root, executable, mode string) (string, error) {
	if mode != "observe" && mode != "enforce" {
		return "", errors.New("invalid mode")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, ".github", "hooks")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "uco.json")
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("%s already exists; refusing to overwrite", path)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	// Command hook accepts a shell command string; quote paths safely for POSIX shells.
	cmd := shellQuote(executable) + " hook --agent copilot --mode " + mode + " --root " + shellQuote(root) + " --audit " + shellQuote(filepath.Join(root, ".github", "hooks", "uco-audit.jsonl"))
	cfg := map[string]any{"version": 1, "hooks": map[string]any{"preToolUse": []any{map[string]any{"type": "command", "command": cmd, "timeoutSec": 10}}}}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, append(b, '\n'), 0600); err != nil {
		return "", err
	}
	return path, nil
}
func Uninstall(root string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	path := filepath.Join(root, ".github", "hooks", "uco.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !strings.Contains(string(b), " hook --agent copilot ") {
		return errors.New("not a UCO-owned hook file; refusing to remove")
	}
	return os.Remove(path)
}
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
