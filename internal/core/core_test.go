package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadAndRedaction(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Test.java"), []byte("class Test {}\napi_key=abc123\nline3\nline4\n"), 0600)
	e, _ := New(dir, 2)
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
	e, _ := New(dir, 2)
	if _, err := e.Resolve("../outside"); err == nil {
		t.Fatal("traversal accepted")
	}
	os.WriteFile(filepath.Join(dir, ".env"), []byte("x"), 0600)
	if _, err := e.Read(".env", 1, 2); err == nil {
		t.Fatal("sensitive file accepted")
	}
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "data"), []byte("x"), 0600)
	os.Symlink(outside, filepath.Join(dir, "link"))
	if _, err := e.Resolve("link/data"); err == nil {
		t.Fatal("symlink accepted")
	}
}
func TestFilter(t *testing.T) {
	e, _ := New(t.TempDir(), 350)
	r := e.Filter("progress\nERROR: failed\nERROR: failed\npassword=abc\nBUILD FAILED\n")
	if strings.Contains(r.Content, "password=abc") || strings.Count(r.Content, "ERROR: failed") != 1 || !r.Truncated {
		t.Fatalf("unexpected filter: %+v", r)
	}
}
