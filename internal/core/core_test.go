package core

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadAndRedaction(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Test.java"), []byte("class Test {}\napi_key=abc123\nline3\nline4\n"), 0600); err != nil {
		t.Fatal(err)
	}
	e, err := New(dir, 2)
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Read("Test.java", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Truncated || strings.Contains(r.Content, "abc123") || r.TotalLines != 4 {
		t.Fatalf("unexpected result: %+v", r)
	}
}
func TestTraversalAndSymlink(t *testing.T) {
	dir := t.TempDir()
	e, err := New(dir, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Resolve("../outside"); err == nil {
		t.Fatal("traversal accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Read(".env", 1, 2); err == nil {
		t.Fatal("sensitive file accepted")
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "data"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := e.Resolve("link/data"); err == nil {
		t.Fatal("symlink accepted")
	}
}
func TestFilter(t *testing.T) {
	e, err := New(t.TempDir(), 350)
	if err != nil {
		t.Fatal(err)
	}
	r := e.Filter("progress\nERROR: failed\nERROR: failed\npassword=abc\nBUILD FAILED\n")
	if strings.Contains(r.Content, "password=abc") || strings.Count(r.Content, "ERROR: failed") != 1 || !r.Truncated {
		t.Fatalf("unexpected filter: %+v", r)
	}
}

func TestReadRangeOverflow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("first\nsecond\n"), 0600); err != nil {
		t.Fatal(err)
	}
	e, err := New(dir, 350)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Read("file", math.MaxInt, 0); err == nil || !strings.Contains(err.Error(), "exceeds total") {
		t.Fatalf("expected out-of-range error, got %v", err)
	}
	r, err := e.Read("file", 1, math.MaxInt)
	if err != nil || r.Content != "first\nsecond" {
		t.Fatalf("unexpected result: %+v, %v", r, err)
	}
}

func TestRecordErrorIdentity(t *testing.T) {
	e, err := New(t.TempDir(), 350)
	if err != nil {
		t.Fatal(err)
	}
	e.MetricsPath = filepath.Join(e.Root, "missing", "metrics.jsonl")
	if err := e.record("read", 1); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing directory error, got %v", err)
	}
}
