package cleanup

import (
	"path/filepath"
	"testing"
)

func TestWindowsRegistryResolvesPathsFromEnvironment(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Windows")
	programData := filepath.Join(t.TempDir(), "ProgramData")
	local := filepath.Join(t.TempDir(), "Local")
	registry := NewWindowsRegistryWithEnv(map[string]string{
		"WINDIR":       root,
		"ProgramData":  programData,
		"LOCALAPPDATA": local,
		"TEMP":         filepath.Join(local, "TempOverride"),
	})
	targets := registry.Targets()
	if len(targets) < 15 {
		t.Fatalf("targets=%d, want all registered Windows locations", len(targets))
	}
	byID := make(map[string]Target, len(targets))
	for _, target := range targets {
		if _, exists := byID[target.ID]; exists {
			t.Fatalf("duplicate target ID %q", target.ID)
		}
		byID[target.ID] = target
	}
	if got, want := byID["W01"].Path, filepath.Join(local, "TempOverride"); got != want {
		t.Fatalf("user temp path=%q, want %q", got, want)
	}
	if got, want := byID["W02"].Path, filepath.Join(root, "SoftwareDistribution", "Download"); got != want {
		t.Fatalf("update path=%q, want %q", got, want)
	}
	if got, want := byID["W06"].Safety, SafetyProtected; got != want {
		t.Fatalf("Package Cache safety=%q, want %q", got, want)
	}
	if byID["W06"].canDelete() || byID["W08"].canDelete() || byID["W15"].canDelete() {
		t.Fatal("protected Package Cache, Prefetch, and MEMORY.DMP must not be deletable")
	}
	if !byID["W02"].canDelete() || byID["W02"].condition != conditionUpdateServices {
		t.Fatal("Windows Update target must be conditional and service-gated")
	}
	if byID["W09"].condition != conditionWERService {
		t.Fatal("Windows Error Reporting cleanup must be service-gated")
	}
}

func TestWindowsRegistryUnresolvedPathsRemainVisible(t *testing.T) {
	registry := NewWindowsRegistryWithEnv(nil)
	if len(registry.Targets()) == 0 {
		t.Fatal("registry must retain definitions when environment variables are absent")
	}
	for _, target := range registry.Targets() {
		if target.Available {
			t.Fatalf("target %s unexpectedly resolved without environment variables: %q", target.ID, target.Path)
		}
	}
}

func TestNewRegistryRejectsDuplicateIDs(t *testing.T) {
	_, err := NewRegistry([]Target{
		{ID: "W99", Path: t.TempDir(), Safety: SafetySafe},
		{ID: "W99", Path: t.TempDir(), Safety: SafetyProtected},
	})
	if err == nil {
		t.Fatal("expected duplicate target ID error")
	}
}

func TestTargetFilePoliciesAreNarrow(t *testing.T) {
	wer := Target{rule: ruleWERReports}
	if !wer.allowsFile(filepath.Join("ReportQueue", "old.wer")) || !wer.allowsFile(filepath.Join("ReportArchive", "old.wer")) {
		t.Fatal("WER queue/archive files should match the policy")
	}
	if wer.allowsFile(filepath.Join("Store", "state.dat")) {
		t.Fatal("unrelated WER data must not match the cleanup policy")
	}
	explorer := Target{rule: ruleExplorer}
	if !explorer.allowsFile("thumbcache_256.db") || explorer.allowsFile("settings.db") {
		t.Fatal("Explorer policy must only match icon/thumbnail cache databases")
	}
}
