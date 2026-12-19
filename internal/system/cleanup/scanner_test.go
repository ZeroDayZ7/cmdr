package cleanup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	system "github.com/zerodayz7/cmdr/internal/system"
)

func testEngine(t *testing.T, targets ...Target) *Engine {
	t.Helper()
	registry, err := NewRegistry(targets)
	if err != nil {
		t.Fatal(err)
	}
	engine := NewEngine(registry)
	engine.Now = func() time.Time { return time.Now().Add(48 * time.Hour) }
	engine.condition = func(context.Context, Target) error { return nil }
	engine.identity = func(path string) (FileIdentity, error) {
		info, err := os.Lstat(path)
		if err != nil {
			return FileIdentity{}, err
		}
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return FileIdentity{}, errors.New("not a plain file")
		}
		return FileIdentity{Size: info.Size(), ModifiedAt: info.ModTime()}, nil
	}
	return engine
}

func safeTarget(id, root string) Target {
	return Target{
		ID: id, Name: id, Path: root, Safety: SafetySafe, Available: true,
		Operations: []Operation{OperationScan, OperationDelete}, minimumAge: time.Hour, rule: ruleOldFiles,
	}
}

func TestScanCountsFilesDirectoriesAndLargest(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"small.tmp": "abc", "large.tmp": "0123456789"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "Thumbs.db"), []byte("excluded"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine := testEngine(t, safeTarget("W90", root))
	report, err := engine.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Targets) != 1 {
		t.Fatalf("targets=%d, want 1", len(report.Targets))
	}
	got := report.Targets[0]
	if got.Files != 2 || got.Directories != 2 || got.TotalBytes != 13 || got.SkippedFiles != 1 || got.Skipped != 1 {
		t.Fatalf("unexpected target statistics: %+v", got)
	}
	if got.EligibleFiles != 2 || got.EligibleBytes != 13 || !got.Cleanable {
		t.Fatalf("unexpected eligible statistics: %+v", got)
	}
	if len(got.LargestFiles) != 2 || got.LargestFiles[0].Size != 10 {
		t.Fatalf("largest files are not descending: %+v", got.LargestFiles)
	}
}

func TestScanKeepsMissingLocationVisible(t *testing.T) {
	target := safeTarget("W91", filepath.Join(t.TempDir(), "missing"))
	engine := testEngine(t, target)
	report, err := engine.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Targets) != 1 || report.Targets[0].Status != "not_found" || report.Targets[0].Target.Available {
		t.Fatalf("missing target not reported correctly: %+v", report.Targets)
	}
}

func TestScanReportsAccessAndTraversalErrors(t *testing.T) {
	root := t.TempDir()
	engine := testEngine(t, safeTarget("W92", root))
	engine.scan = func(context.Context, system.Options) (system.Result, error) {
		return system.Result{}, os.ErrPermission
	}
	report, err := engine.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if report.Errors != 1 || report.Targets[0].Status != "scan_error" || len(report.Targets[0].Errors) != 1 {
		t.Fatalf("access failure not represented: %+v", report)
	}
}

func TestScanCancellation(t *testing.T) {
	engine := testEngine(t, safeTarget("W93", t.TempDir()))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := engine.Scan(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Scan error=%v, want context cancellation", err)
	}
}

func TestConditionalGateBlocksCandidateEligibility(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "payload.tmp"), []byte("update"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := safeTarget("W98", root)
	target.condition = conditionUpdateServices
	engine := testEngine(t, target)
	engine.condition = func(context.Context, Target) error { return errors.New("update service is active") }
	report, err := engine.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := report.Targets[0]
	if got.Files != 1 || got.EligibleFiles != 0 || got.Cleanable || got.EligibilityReason != "update service is active" {
		t.Fatalf("conditional gate did not fail closed: %+v", got)
	}
}

func TestCacheJSONUsesSeparateSchemaAndSkippedFileCount(t *testing.T) {
	report := ScanReport{
		SchemaVersion: ReportSchemaVersion,
		Targets: []TargetReport{{
			Target:       Target{ID: "W99", Path: `C:\Temp`, Safety: SafetySafe},
			SkippedFiles: 2,
		}},
	}
	var output bytes.Buffer
	if err := WriteJSON(&output, report); err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(output.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid cache JSON: %v", err)
	}
	if decoded["schema_version"] != ReportSchemaVersion {
		t.Fatalf("schema_version=%v, want %s", decoded["schema_version"], ReportSchemaVersion)
	}
	if _, exists := decoded["entries"]; exists {
		t.Fatal("cache report must not reuse/alter the system scan entries contract")
	}
}
