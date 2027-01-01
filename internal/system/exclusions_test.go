package system

import (
	"os"
	"path/filepath"
	"strings"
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

func TestExclusionsPatternContract(t *testing.T) {
	root := t.TempDir()
	m := NewExclusions(root)
	m.AddLines([]string{
		"*.log",
		"foo/bar",
		"/root/exact",
		"cache/**/result.txt",
		"build/",
	})

	if !m.Match(filepath.Join(root, "deep", "app.log"), false) {
		t.Fatal("*.log should match in all subdirectories")
	}
	if !m.Match(filepath.Join(root, "foo", "bar"), false) {
		t.Fatal("foo/bar should match relative to scan root")
	}
	if m.Match(filepath.Join(root, "foo", "bar", "child"), false) {
		t.Fatal("foo/bar should be an exact relative-path rule")
	}
	if !m.Match(filepath.Join(root, "root", "exact"), false) {
		t.Fatal("/root/exact should match the exact scan-root-relative path")
	}
	if m.Match(filepath.Join(root, "root", "exact", "child"), false) {
		t.Fatal("/root/exact should not match descendants")
	}
	if !m.Match(filepath.Join(root, "cache", "result.txt"), false) {
		t.Fatal("** should match zero path segments")
	}
	if !m.Match(filepath.Join(root, "cache", "a", "b", "result.txt"), false) {
		t.Fatal("** should match multiple path segments")
	}
	if !m.Match(filepath.Join(root, "build"), true) {
		t.Fatal("trailing slash should match a directory")
	}
	if m.Match(filepath.Join(root, "build"), false) {
		t.Fatal("trailing slash should not match a file")
	}
}

func TestDefaultIgnoreContentIsConservative(t *testing.T) {
	content := DefaultIgnoreContent()
	for _, active := range []string{"\nnode_modules/", "\n.git/", "\ntarget/", "\nvendor/", "\ndist/", "\nbuild/"} {
		if strings.Contains(content, active) {
			t.Fatalf("default ignore content activates broad rule %q", active)
		}
	}
}
