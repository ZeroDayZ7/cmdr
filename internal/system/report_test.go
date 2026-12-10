package system

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteJSONProducesValidReport(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	result, err := WriteJSON(context.Background(), &out, root, NewExclusions(root))
	if err != nil {
		t.Fatal(err)
	}
	var report Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if report.SchemaVersion != SchemaVersion {
		t.Fatalf("schema=%q", report.SchemaVersion)
	}
	if report.Summary.FilesScanned != 1 || report.Summary.TotalSize != 3 {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}
	if len(report.Entries) == 0 {
		t.Fatal("report has no entries")
	}
	if result.Summary.FilesScanned != 1 {
		t.Fatalf("returned summary=%+v", result.Summary)
	}
}

func TestWriteJSONMissingRootIsValid(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")
	var out bytes.Buffer
	_, err := WriteJSON(context.Background(), &out, root, NewExclusions(root))
	if err == nil {
		t.Fatal("missing root should fail")
	}
	var report Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if report.Summary.ErrorsCount != 1 || len(report.Errors) != 1 {
		t.Fatalf("unexpected root error report: %+v %+v", report.Summary, report.Errors)
	}
}

func TestWriteTextDoesNotPrintEntries(t *testing.T) {
	var out bytes.Buffer
	result := Result{Summary: Summary{DirectoriesScanned: 2, FilesScanned: 3, TotalSize: 42}}
	if err := WriteText(&out, "C:\\scan", result, reportTestTime(1), reportTestTime(2)); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if len(text) == 0 || text == "" {
		t.Fatal("empty text report")
	}
	for _, want := range []string{"Scan location:", "Directories scanned:", "Files scanned:", "Total size:"} {
		if !bytes.Contains([]byte(text), []byte(want)) {
			t.Fatalf("text report missing %q", want)
		}
	}
}

func reportTestTime(unused int) (t time.Time) {
	return time.Unix(int64(unused), 0).UTC()
}

func TestWriteJSONNoErrorsContainsEmptyArray(t *testing.T) {
	root := t.TempDir()
	var out bytes.Buffer
	result, err := WriteJSON(context.Background(), &out, root, NewExclusions(root))
	if err != nil {
		t.Fatal(err)
	}
	var report Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if len(report.Errors) != 0 {
		t.Fatalf("report contains errors: %+v", report.Errors)
	}
	if result.Summary.FilesScanned != 0 {
		t.Fatalf("returned summary=%+v", result.Summary)
	}
	if !bytes.Contains(out.Bytes(), []byte(`"errors": []`)) {
		t.Fatalf("errors should serialize as an empty array, got: %s", out.String())
	}
}

func TestEntryCreatedAtAndAttributesJSON(t *testing.T) {
	created := time.Date(2024, 5, 10, 12, 30, 0, 123456789, time.UTC)
	hidden := true
	system := false
	entry := Entry{
		Type:       EntryFile,
		CreatedAt:  &created,
		Attributes: &FileAttributes{Hidden: &hidden, System: &system},
	}
	data, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"created_at":"2024-05-10T12:30:00.123456789Z"`)) {
		t.Fatalf("created_at serialization missing or invalid: %s", data)
	}
	if !bytes.Contains(data, []byte(`"hidden":true`)) || !bytes.Contains(data, []byte(`"system":false`)) {
		t.Fatalf("attribute serialization missing: %s", data)
	}

	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := decoded["created_at"]; !ok {
		t.Fatal("created_at should be present")
	}
}

func TestEntryMissingCreatedAtAndAttributesJSON(t *testing.T) {
	data, err := json.Marshal(Entry{Type: EntryFile})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := decoded["created_at"]; ok {
		t.Fatal("missing created_at should be omitted")
	}
	if _, ok := decoded["attributes"]; ok {
		t.Fatal("unavailable attributes should be omitted")
	}
}
