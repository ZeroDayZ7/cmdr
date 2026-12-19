package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCleanDeletesOnlyEligibleFilesAndReportsFailures(t *testing.T) {
	root := t.TempDir()
	deletedPath := filepath.Join(root, "delete.tmp")
	lockedPath := filepath.Join(root, "locked.tmp")
	if err := os.WriteFile(deletedPath, []byte("delete"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockedPath, []byte("locked"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine := testEngine(t, safeTarget("W94", root))
	engine.delete = func(_ context.Context, _ string, candidate FileCandidate) error {
		if filepath.Base(candidate.Path) == "locked.tmp" {
			return os.ErrPermission
		}
		return os.Remove(candidate.Path)
	}
	reviewed, err := engine.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cleaned, err := engine.Clean(context.Background(), reviewed)
	if err != nil {
		t.Fatal(err)
	}
	if cleaned.DeletedFiles != 1 || cleaned.FailedFiles != 1 {
		t.Fatalf("cleanup summary=%+v, want one deletion and one failure", cleaned)
	}
	if _, err := os.Stat(deletedPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("eligible file remains: %v", err)
	}
	if _, err := os.Stat(lockedPath); err != nil {
		t.Fatalf("failed file should remain: %v", err)
	}
}

func TestCleanNeverDeletesProtectedLocation(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "keep.log")
	if err := os.WriteFile(path, []byte("protected"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := Target{ID: "W95", Name: "protected", Path: root, Safety: SafetyProtected, Available: true, Operations: []Operation{OperationScan}}
	engine := testEngine(t, target)
	called := false
	engine.delete = func(context.Context, string, FileCandidate) error { called = true; return nil }
	reviewed, err := engine.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cleaned, err := engine.Clean(context.Background(), reviewed)
	if err != nil {
		t.Fatal(err)
	}
	if called || cleaned.DeletedFiles != 0 {
		t.Fatalf("protected target reached deletion: called=%v report=%+v", called, cleaned)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("protected file was removed: %v", err)
	}
}

func TestCleanAbortsWhenFreshScanChanges(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "changing.tmp")
	if err := os.WriteFile(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine := testEngine(t, safeTarget("W96", root))
	reviewed, err := engine.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("different contents"), 0o600); err != nil {
		t.Fatal(err)
	}
	called := false
	engine.delete = func(context.Context, string, FileCandidate) error { called = true; return nil }
	cleaned, err := engine.Clean(context.Background(), reviewed)
	if !errors.Is(err, ErrPlanChanged) || called || cleaned.DeletedFiles != 0 {
		t.Fatalf("changed plan should fail closed: err=%v called=%v report=%+v", err, called, cleaned)
	}
}

func TestCleanHonorsCancellation(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file.tmp"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine := testEngine(t, safeTarget("W97", root))
	reviewed, err := engine.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	engine.delete = func(context.Context, string, FileCandidate) error { called = true; return nil }
	_, err = engine.Clean(ctx, reviewed)
	if !errors.Is(err, context.Canceled) || called {
		t.Fatalf("canceled cleanup performed work: err=%v called=%v", err, called)
	}
}
