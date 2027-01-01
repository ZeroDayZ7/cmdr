//go:build windows

package system

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zerodayz7/cmdr/internal/system/cleanup"
)

func TestSystemCacheDeleteDryRunKeepsFiles(t *testing.T) {
	base, registry, file := prepareCacheCommandFixture(t)
	command := newSystemCacheDeleteCmd(func() *cleanup.Engine {
		return cleanup.NewEngine(registry)
	})
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetIn(strings.NewReader(""))
	command.SetArgs([]string{"-w", "--dry-run"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "DRY RUN") {
		t.Fatalf("dry-run status missing from output: %s", output.String())
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("dry-run deleted a file beneath %s: %v", base, err)
	}
}

func TestSystemCacheDeleteYesDeletesOnlyFixtureFile(t *testing.T) {
	_, registry, file := prepareCacheCommandFixture(t)
	command := newSystemCacheDeleteCmd(func() *cleanup.Engine {
		return cleanup.NewEngine(registry)
	})
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs([]string{"-w", "--yes"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("--yes did not remove the eligible fixture file: %v\noutput:\n%s", err, output.String())
	}
	if !strings.Contains(output.String(), "Deleted files: 1") {
		t.Fatalf("cleanup summary missing: %s", output.String())
	}
}

func TestSystemCacheDeleteDeclineKeepsFiles(t *testing.T) {
	_, registry, file := prepareCacheCommandFixture(t)
	command := newSystemCacheDeleteCmd(func() *cleanup.Engine {
		return cleanup.NewEngine(registry)
	})
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetIn(strings.NewReader("n\n"))
	command.SetArgs([]string{"-w"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("declining cleanup removed a fixture file: %v", err)
	}
	if !strings.Contains(output.String(), "Cleanup canceled") {
		t.Fatalf("decline status missing: %s", output.String())
	}
}

func prepareCacheCommandFixture(t *testing.T) (string, cleanup.Registry, string) {
	t.Helper()
	base := t.TempDir()
	windir := filepath.Join(base, "Windows")
	programData := filepath.Join(base, "ProgramData")
	local := filepath.Join(base, "Local")
	userTemp := filepath.Join(local, "Temp")
	for _, path := range []string{windir, programData, local, userTemp} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(userTemp, "old.tmp")
	if err := os.WriteFile(file, []byte("fixture data"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	registry := cleanup.NewWindowsRegistryWithEnv(map[string]string{
		"WINDIR": windir, "SystemRoot": windir, "ProgramData": programData,
		"LOCALAPPDATA": local, "TEMP": userTemp,
	})
	return base, registry, file
}
