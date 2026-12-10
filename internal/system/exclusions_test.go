package system

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExclusionsDirectoryAndWildcard(t *testing.T) {
	root := t.TempDir()
	m := NewExclusions(root)
	m.AddLines([]string{
		"# comment",
		"node_modules/",
		"*.tmp",
		"cache/**/result.txt",
	})

	if !m.Match(filepath.Join(root, "node_modules"), true) {
		t.Fatal("directory rule did not match")
	}
	if !m.Match(filepath.Join(root, "nested", "file.tmp"), false) {
		t.Fatal("wildcard file rule did not match")
	}
	if m.Match(filepath.Join(root, "keep.txt"), false) {
		t.Fatal("unexpected exclusion")
	}
	if !m.Match(filepath.Join(root, "cache", "a", "b", "result.txt"), false) {
		t.Fatal("double-star rule did not match")
	}
}

func TestExclusionsLoadFileAndRelativePath(t *testing.T) {
	root := t.TempDir()
	ignore := filepath.Join(t.TempDir(), IgnoreFileName)
	if err := os.WriteFile(ignore, []byte("build/\n*.log\ncache/output\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewExclusions(root)
	if err := m.LoadFile(ignore); err != nil {
		t.Fatal(err)
	}
	if !m.Match(filepath.Join(root, "build"), true) {
		t.Fatal("build directory did not match")
	}
	if !m.Match(filepath.Join(root, "cache", "output"), false) {
		t.Fatal("relative path did not match")
	}
	if !m.Match(filepath.Join(root, "deep", "scan.log"), false) {
		t.Fatal("wildcard did not match")
	}
}

func TestExclusionsQuestionMark(t *testing.T) {
	root := t.TempDir()
	m := NewExclusions(root)
	m.AddPattern("file?.txt")
	if !m.Match(filepath.Join(root, "file1.txt"), false) {
		t.Fatal("question mark wildcard did not match")
	}
	if m.Match(filepath.Join(root, "file10.txt"), false) {
		t.Fatal("question mark wildcard matched too many characters")
	}
}
