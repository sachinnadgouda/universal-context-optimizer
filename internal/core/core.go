package core

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const DefaultMaxLines = 350
const MaxInputBytes int64 = 8 << 20

var sensitive = regexp.MustCompile(`(?i)(^|/)(\.env(?:\..*)?|id_(rsa|ed25519)|.*\.(pem|key|p12|pfx)|credentials(?:\..*)?|secrets?(?:\..*)?)$`)
var secretLine = regexp.MustCompile(`(?i)(password|api[_-]?key|secret|token|authorization|private[_-]?key)\s*[:=]\s*\S+`)

type Engine struct {
	Root        string
	MaxLines    int
	MetricsPath string
}
type Result struct {
	Status     string `json:"status"`
	Path       string `json:"path,omitempty"`
	Start      int    `json:"start,omitempty"`
	End        int    `json:"end,omitempty"`
	TotalLines int    `json:"total_lines,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
	Content    string `json:"content,omitempty"`
	Message    string `json:"message,omitempty"`
}

func New(root string, maxLines int) (*Engine, error) {
	if maxLines <= 0 {
		maxLines = DefaultMaxLines
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("workspace is not a directory")
	}
	return &Engine{Root: real, MaxLines: maxLines}, nil
}
func (e *Engine) Resolve(path string) (string, error) {
	if path == "" {
		return "", errors.New("empty path")
	}
	candidate := path
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(e.Root, candidate)
	}
	abs, err := filepath.Abs(candidate)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(e.Root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errors.New("path outside workspace")
	}
	// Refuse all symlinks, including symlinked parents. This also avoids accidental traversal into external trees.
	current := e.Root
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		fi, err := os.Lstat(current)
		if err != nil {
			return "", err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("symlink paths are prohibited")
		}
	}
	if sensitive.MatchString(filepath.ToSlash(rel)) {
		return "", errors.New("sensitive file path blocked")
	}
	return abs, nil
}
func (e *Engine) Read(path string, start, end int) (Result, error) {
	p, err := e.Resolve(path)
	if err != nil {
		return Result{}, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return Result{}, err
	}
	if !fi.Mode().IsRegular() {
		return Result{}, errors.New("not a regular file")
	}
	if fi.Size() > MaxInputBytes {
		return Result{}, errors.New("file exceeds 8 MiB limit")
	}
	f, err := os.Open(p)
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	if start < 1 {
		start = 1
	}
	if end < start || end-start >= e.MaxLines {
		if e.MaxLines-1 > math.MaxInt-start {
			end = math.MaxInt
		} else {
			end = start + (e.MaxLines - 1)
		}
	}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	var lines []string
	total := 0
	for scanner.Scan() {
		total++
		if total >= start && total <= end {
			s := scanner.Text()
			if secretLine.MatchString(s) {
				s = "[REDACTED SENSITIVE LINE]"
			}
			lines = append(lines, s)
		}
	}
	if err := scanner.Err(); err != nil {
		return Result{}, err
	}
	if start > total && total > 0 {
		return Result{}, fmt.Errorf("start line %d exceeds total %d", start, total)
	}
	actualEnd := start - 1 + len(lines)
	r := Result{Status: "ok", Path: path, Start: start, End: actualEnd, TotalLines: total, Truncated: start > 1 || actualEnd < total, Content: strings.Join(lines, "\n")}
	e.Record("read", len(r.Content))
	return r, nil
}
func (e *Engine) Count(path string) (int, error) {
	p, err := e.Resolve(path)
	if err != nil {
		return 0, err
	}
	f, err := os.Open(p)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > MaxInputBytes {
		return 0, errors.New("invalid file size or type")
	}
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 64*1024), 1024*1024)
	n := 0
	for s.Scan() {
		n++
	}
	return n, s.Err()
}
func (e *Engine) Filter(input string) Result {
	var out []string
	seen := map[string]int{}
	omitted := 0
	for _, line := range strings.Split(input, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		important := strings.Contains(lower, "error") || strings.Contains(lower, "fail") || strings.Contains(lower, "exception") || strings.Contains(lower, "warning") || strings.Contains(lower, "caused by") || strings.Contains(lower, "tests run") || strings.Contains(lower, "build successful") || strings.Contains(lower, "build failed") || strings.Contains(lower, " at ") || strings.HasPrefix(trimmed, "at ") || strings.Contains(lower, "compilation") || strings.Contains(lower, "security")
		if !important {
			omitted++
			continue
		}
		if secretLine.MatchString(line) {
			line = "[REDACTED SENSITIVE LINE]"
		}
		if seen[line] > 0 {
			seen[line]++
			omitted++
			continue
		}
		seen[line]++
		if len(out) >= 200 {
			omitted++
			continue
		}
		out = append(out, line)
	}
	result := Result{Status: "ok", Content: strings.Join(out, "\n"), Truncated: omitted > 0, Message: fmt.Sprintf("%d lines omitted; filtering is lossy; retain original log for verification", omitted)}
	e.Record("filter", len(result.Content))
	return result
}
func (e *Engine) Record(op string, bytes int) {
	if e.MetricsPath == "" {
		return
	}
	if err := e.record(op, bytes); err != nil {
		fmt.Fprintf(os.Stderr, "uco: failed to record metrics: %v\n", err)
	}
}

func (e *Engine) record(op string, bytes int) error {
	f, err := os.OpenFile(e.MetricsPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("open metrics: %w", err)
	}
	writeErr := json.NewEncoder(f).Encode(map[string]any{"time": time.Now().UTC().Format(time.RFC3339), "operation": op, "returned_bytes": bytes})
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return fmt.Errorf("write metrics: %w", err)
	}
	return nil
}
