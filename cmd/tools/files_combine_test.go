package tools

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFilesCombineFileFlagDefaultsAndIndependentState(t *testing.T) {
	first := NewFilesCombineCmd()
	second := NewFilesCombineCmd()

	flag := first.Flags().Lookup("file")
	if flag == nil {
		t.Fatal("file flag missing")
	}
	if flag.NoOptDefVal != "zmienione-pliki.txt" {
		t.Fatalf("file NoOptDefVal = %q", flag.NoOptDefVal)
	}
	assertToolsStringFlag(t, first, "file", "")
	assertToolsStringFlag(t, second, "file", "")

	if err := first.Flags().Set("file", "lista.txt"); err != nil {
		t.Fatal(err)
	}
	assertToolsStringFlag(t, first, "file", "lista.txt")
	assertToolsStringFlag(t, second, "file", "")
}

func TestReadFilesCombineListRelativeToProjectRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/list"), 0o600); err != nil {
		t.Fatal(err)
	}
	subdir := filepath.Join(root, "cmd", "nested")
	if err := os.MkdirAll(subdir, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"a.go", "folder with spaces/data.json", "folder with spaces/dupe.go"} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	listPath := filepath.Join(root, "zmienione-pliki.txt")
	separator := "/"
	lines := strings.Join([]string{
		"",
		"  # comment",
		"a.go",
		"folder with spaces/data.json",
		strings.ReplaceAll("folder with spaces\\dupe.go", "\\", separator),
		"a.go",
		"missing.go",
		"../outside.go",
		"outside/../../escape.go",
	}, "\n")
	if err := os.WriteFile(listPath, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}

	resolvedRoot, err := findFilesCombineProjectRoot(subdir)
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	files, err := readFilesCombineList(resolvedRoot, "zmienione-pliki.txt", &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("listed files = %v, stderr = %s", files, stderr.String())
	}
	if stderr.Len() == 0 {
		t.Fatal("missing and unsafe entries should produce warnings")
	}
}

func TestReadFilesCombineListCustomNameAndDuplicate(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/list"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "one.go"), []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "lista.txt"), []byte("one.go\r\none.go\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	files, err := readFilesCombineList(root, "lista.txt", &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("duplicates were not removed: %v", files)
	}
}

func TestReadFilesCombineListMissingList(t *testing.T) {
	root := t.TempDir()
	var stderr bytes.Buffer
	_, err := readFilesCombineList(root, "missing.txt", &stderr)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(root, "missing.txt")) {
		t.Fatalf("missing list error = %v", err)
	}
}

func TestPathWithinRootWindowsCaseAndSeparators(t *testing.T) {
	root := t.TempDir()
	inside, err := filepath.Abs(filepath.Join(root, "Sub", "file.go"))
	if err != nil {
		t.Fatal(err)
	}
	ok, err := pathWithinRoot(root, inside)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("inside path %q should remain within root %q", inside, root)
	}

	outside := filepath.Join(filepath.Dir(root), "outside.go")
	ok, err = pathWithinRoot(root, outside)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatalf("outside path %q should be rejected for root %q", outside, root)
	}

	if runtime.GOOS == "windows" {
		mixedCaseRoot := strings.ToUpper(root)
		mixedCaseInside := strings.ReplaceAll(inside, "\\", "/")
		ok, err = pathWithinRoot(mixedCaseRoot, mixedCaseInside)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Fatalf("case-insensitive inside path %q should remain within root %q", mixedCaseInside, mixedCaseRoot)
		}
	}
}

func TestReadFilesCombineListRejectsDirectoryAndSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "target.go"), []byte("package x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(root, "target.go"), filepath.Join(root, "link.go")); err != nil {
			t.Skipf("cannot create symlink: %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "list.txt"), []byte("dir\ntarget.go\nlink.go\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	files, err := readFilesCombineList(root, "list.txt", &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if len(files) != 1 {
			t.Fatalf("directory and symlink should be handled safely, got %v", files)
		}
	} else if len(files) != 1 {
		t.Fatalf("directory and symlink should be skipped, got %v", files)
	}
}

func TestFilesCombineListWithExtensionFilter(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/list"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"one.go": "package one", "two.json": "{}", "three.txt": "three"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "zmienione-pliki.txt"), []byte("one.go\ntwo.json\nthree.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWD) }()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}

	cmd := NewFilesCombineCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"-f", "-e", "go,json", "-n", "result.txt"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}

	output, err := os.ReadFile(filepath.Join(root, "result.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(output)
	if !strings.Contains(text, "package one") || !strings.Contains(text, "{}") {
		t.Fatalf("filtered output missing allowed files: %s", text)
	}
	if strings.Contains(text, "three") {
		t.Fatalf("filtered output contains disallowed file: %s", text)
	}
}

func TestFilesCombineExtensionOnlyWithoutFileList(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/scan"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "one.go"), []byte("package one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "one.txt"), []byte("not included"), 0o600); err != nil {
		t.Fatal(err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWD) }()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}

	cmd := NewFilesCombineCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"-e", "go", "-n", "result.txt"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}

	output, err := os.ReadFile(filepath.Join(root, "result.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(output)
	if !strings.Contains(text, "package one") {
		t.Fatalf("extension-only scan missing go file: %s", text)
	}
	if strings.Contains(text, "not included") {
		t.Fatalf("extension-only scan included txt file: %s", text)
	}
}

func TestReadFilesCombineListAbsolutePathContainment(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "project")
	outside := filepath.Join(parent, "outside.txt")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/list"), 0o600); err != nil {
		t.Fatal(err)
	}
	insideList := filepath.Join(root, "inside.txt")
	if err := os.WriteFile(filepath.Join(root, "inside.go"), []byte("package inside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(insideList, []byte("inside.go\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("inside.go\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	files, err := readFilesCombineList(root, insideList, &stderr)
	if err != nil {
		t.Fatalf("absolute inside-project list rejected: %v", err)
	}
	if len(files) != 1 || files[0] != filepath.Join(root, "inside.go") {
		t.Fatalf("absolute inside-project list result = %v", files)
	}

	if _, err := readFilesCombineList(root, outside, &stderr); err == nil {
		t.Fatal("absolute outside-project list was accepted")
	}

	outsideByRelativeName := filepath.Join("..", filepath.Base(outside))
	if _, err := readFilesCombineList(root, outsideByRelativeName, &stderr); err == nil {
		t.Fatal("relative outside-project list was accepted")
	}
}

func TestReadFilesCombineListRejectsOutsideSymlinkInParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation is environment-dependent on Windows")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "project")
	outsideDir := filepath.Join(parent, "outside")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "list.txt"), []byte("secret.go\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(root, "linked")); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}

	listPath := filepath.Join(root, "linked", "list.txt")
	if _, err := readFilesCombineList(root, listPath, &bytes.Buffer{}); err == nil {
		t.Fatal("file list through outside symlinked parent was accepted")
	}

	directLink := filepath.Join(root, "direct-list.txt")
	outsideList := filepath.Join(outsideDir, "list.txt")
	if err := os.Symlink(outsideList, directLink); err != nil {
		t.Skipf("cannot create direct file-list symlink: %v", err)
	}
	if _, err := readFilesCombineList(root, directLink, &bytes.Buffer{}); err == nil {
		t.Fatal("direct symlink file list was accepted")
	}
}

func TestResolveListedFileRejectsOutsideAndParentSymlinks(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "project")
	outsideDir := filepath.Join(parent, "outside")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideFile := filepath.Join(outsideDir, "outside.go")
	if err := os.WriteFile(outsideFile, []byte("package outside"), 0o600); err != nil {
		t.Fatal(err)
	}

	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := resolveListedFile(root, resolvedRoot, "../outside/outside.go"); ok {
		t.Fatal("traversal path was accepted")
	}
	if _, ok := resolveListedFile(root, resolvedRoot, outsideFile); ok {
		t.Fatal("absolute outside-project path was accepted")
	}

	if runtime.GOOS != "windows" {
		if err := os.Symlink(outsideDir, filepath.Join(root, "linked")); err == nil {
			if _, ok := resolveListedFile(root, resolvedRoot, filepath.Join("linked", "outside.go")); ok {
				t.Fatal("outside symlinked parent was accepted")
			}
		}
	}
}

func TestFindFilesCombineProjectRootFromSubdirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test/root"), 0o600); err != nil {
		t.Fatal(err)
	}
	paths := []string{
		root,
		filepath.Join(root, "cmd"),
		filepath.Join(root, "internal", "system"),
		filepath.Join(root, "another", "nested", "dir"),
	}
	for _, dir := range paths {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		got, err := findFilesCombineProjectRoot(dir)
		if err != nil {
			t.Fatalf("FindProjectRoot(%q): %v", dir, err)
		}
		want, err := filepath.Abs(root)
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Clean(want) {
			t.Fatalf("FindProjectRoot(%q) = %q, want %q", dir, got, want)
		}
	}
}

func TestWriteFileContentPreservesNullBytes(t *testing.T) {
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	path := filepath.Join(t.TempDir(), "legacy.bin")
	content := []byte{'a', 0, 'b'}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeFileContent(w, path, "legacy.bin", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(buf.Bytes(), content) {
		t.Fatalf("legacy content with null byte was changed or skipped: %v", buf.Bytes())
	}
}
