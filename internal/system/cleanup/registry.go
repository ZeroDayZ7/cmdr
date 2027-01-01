package cleanup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type SafetyClass string

const (
	SafetySafe        SafetyClass = "SAFE"
	SafetyConditional SafetyClass = "CONDITIONAL"
	SafetyProtected   SafetyClass = "PROTECTED"
)

type Operation string

const (
	OperationScan   Operation = "scan"
	OperationDelete Operation = "delete"
)

type cleanupRule string

const (
	ruleNone       cleanupRule = ""
	ruleOldFiles   cleanupRule = "old_files"
	ruleWERReports cleanupRule = "wer_reports"
	ruleCrashDumps cleanupRule = "crash_dumps"
	ruleExplorer   cleanupRule = "explorer_cache"
)

type condition string

const (
	conditionNone           condition = ""
	conditionUpdateServices condition = "update_services_stopped"
	conditionWERService     condition = "wer_service_stopped"
)

// Target is a resolved entry in the single registry used by scanning and cleanup.
type Target struct {
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Path          string      `json:"path"`
	Description   string      `json:"description"`
	Category      string      `json:"category"`
	Safety        SafetyClass `json:"safety"`
	Available     bool        `json:"available"`
	Operations    []Operation `json:"operations"`
	CleanupPolicy string      `json:"cleanup_policy"`
	MinimumAge    string      `json:"minimum_age,omitempty"`

	minimumAge time.Duration
	rule       cleanupRule
	condition  condition
	singleFile bool
}

// Registry is an immutable snapshot of the centrally defined Windows locations.
type Registry struct {
	targets []Target
}

// NewWindowsRegistry resolves target paths from the current Windows environment.
// Definitions are still returned when environment variables or locations are absent.
func NewWindowsRegistry() Registry {
	keys := []string{"WINDIR", "SystemRoot", "ProgramData", "LOCALAPPDATA", "USERPROFILE", "TEMP", "TMP"}
	env := make(map[string]string, len(keys))
	for _, key := range keys {
		env[key] = os.Getenv(key)
	}
	return NewWindowsRegistryWithEnv(env)
}

// NewWindowsRegistryWithEnv supports deterministic tests and custom Windows environments.
func NewWindowsRegistryWithEnv(env map[string]string) Registry {
	get := func(key string) string { return strings.TrimSpace(env[key]) }
	windowsDir := firstNonEmpty(get("WINDIR"), get("SystemRoot"))
	programData := get("ProgramData")
	localAppData := get("LOCALAPPDATA")
	if localAppData == "" && get("USERPROFILE") != "" {
		localAppData = filepath.Join(get("USERPROFILE"), "AppData", "Local")
	}
	userTemp := firstNonEmpty(get("TEMP"), get("TMP"))
	if userTemp == "" && localAppData != "" {
		userTemp = filepath.Join(localAppData, "Temp")
	}

	join := func(base string, parts ...string) string {
		if base == "" {
			return ""
		}
		return filepath.Clean(filepath.Join(append([]string{base}, parts...)...))
	}
	makeTarget := func(id, name, path, description, category string, safety SafetyClass, rule cleanupRule, age time.Duration, gate condition, singleFile bool) Target {
		operations := []Operation{OperationScan}
		if safety != SafetyProtected && rule != ruleNone {
			operations = append(operations, OperationDelete)
		}
		policy, minimumAge := describePolicy(rule, age, gate, safety)
		return Target{
			ID: id, Name: name, Path: path, Description: description, Category: category,
			Safety: safety, Available: path != "", Operations: operations,
			CleanupPolicy: policy, MinimumAge: minimumAge,
			minimumAge: age, rule: rule, condition: gate, singleFile: singleFile,
		}
	}
	day := 24 * time.Hour
	week := 7 * 24 * time.Hour
	targets := []Target{
		makeTarget("W01", "User Temporary Files", userTemp, "Temporary files for the current user", "temporary", SafetySafe, ruleOldFiles, day, conditionNone, false),
		makeTarget("W02", "Windows Update Download Cache", join(windowsDir, "SoftwareDistribution", "Download"), "Downloaded Windows Update payloads", "windows_update", SafetyConditional, ruleOldFiles, day, conditionUpdateServices, false),
		makeTarget("W03", "Windows Temporary Files", join(windowsDir, "Temp"), "Temporary files under the Windows directory", "temporary", SafetySafe, ruleOldFiles, day, conditionNone, false),
		makeTarget("W04", "Windows Logs", join(windowsDir, "Logs"), "Windows servicing and diagnostic logs", "logs", SafetyProtected, ruleNone, 0, conditionNone, false),
		makeTarget("W05", "System Log Files", join(windowsDir, "System32", "LogFiles"), "System and service log files", "logs", SafetyProtected, ruleNone, 0, conditionNone, false),
		makeTarget("W06", "Package Cache", join(programData, "Package Cache"), "Installer package cache", "installer_data", SafetyProtected, ruleNone, 0, conditionNone, false),
		makeTarget("W07", "Windows Minidump", join(windowsDir, "Minidump"), "System crash minidumps", "diagnostics", SafetyProtected, ruleNone, 0, conditionNone, false),
		makeTarget("W08", "Windows Prefetch", join(windowsDir, "Prefetch"), "Windows application prefetch data", "system_cache", SafetyProtected, ruleNone, 0, conditionNone, false),
		makeTarget("W09", "Windows Error Reporting", join(programData, "Microsoft", "Windows", "WER"), "Queued and archived Windows Error Reporting data", "diagnostics", SafetyConditional, ruleWERReports, week, conditionWERService, false),
		makeTarget("W10", "User Crash Dumps", join(localAppData, "CrashDumps"), "Per-user application crash dumps", "diagnostics", SafetyConditional, ruleCrashDumps, week, conditionNone, false),
		makeTarget("W11", "Explorer Icon and Thumbnail Cache", join(localAppData, "Microsoft", "Windows", "Explorer"), "Explorer icon and thumbnail database files only", "shell_cache", SafetyConditional, ruleExplorer, day, conditionNone, false),
		makeTarget("W12", "DirectX Shader Cache", join(localAppData, "D3DSCache"), "DirectX shader cache files", "graphics_cache", SafetyConditional, ruleOldFiles, day, conditionNone, false),
		makeTarget("W13", "Windows Installer", join(windowsDir, "Installer"), "Windows Installer managed files", "installer_data", SafetyProtected, ruleNone, 0, conditionNone, false),
		makeTarget("W14", "WinSxS Component Store", join(windowsDir, "WinSxS"), "Windows component store", "system_components", SafetyProtected, ruleNone, 0, conditionNone, false),
		makeTarget("W15", "MEMORY.DMP", join(windowsDir, "MEMORY.DMP"), "Full system memory dump", "diagnostics", SafetyProtected, ruleNone, 0, conditionNone, true),
	}
	return Registry{targets: targets}
}

func describePolicy(rule cleanupRule, age time.Duration, gate condition, safety SafetyClass) (string, string) {
	if safety == SafetyProtected || rule == ruleNone {
		return "scan only; deletion prohibited", ""
	}
	minimumAge := age.String()
	var policy string
	switch rule {
	case ruleOldFiles:
		policy = "regular files older than the minimum age"
	case ruleWERReports:
		policy = "files under ReportQueue or ReportArchive older than the minimum age"
	case ruleCrashDumps:
		policy = ".dmp and .hdmp files older than the minimum age"
	case ruleExplorer:
		policy = "iconcache/thumbcache database files and sidecars older than the minimum age"
	default:
		policy = "no deletion rule"
	}
	switch gate {
	case conditionUpdateServices:
		policy += "; Windows Update services must be stopped"
	case conditionWERService:
		policy += "; WerSvc must be stopped"
	}
	return policy, minimumAge
}

// NewRegistry is intended for focused tests and injected, non-system targets.
func NewRegistry(targets []Target) (Registry, error) {
	seen := make(map[string]struct{}, len(targets))
	copyOfTargets := make([]Target, len(targets))
	for i, target := range targets {
		if strings.TrimSpace(target.ID) == "" || strings.TrimSpace(target.Path) == "" {
			return Registry{}, fmt.Errorf("target %d must have an ID and path", i)
		}
		if _, ok := seen[target.ID]; ok {
			return Registry{}, fmt.Errorf("duplicate target ID %q", target.ID)
		}
		seen[target.ID] = struct{}{}
		if target.Safety == "" {
			return Registry{}, fmt.Errorf("target %q must have a safety class", target.ID)
		}
		copyOfTargets[i] = cloneTarget(target)
	}
	return Registry{targets: copyOfTargets}, nil
}

func (r Registry) Targets() []Target {
	result := make([]Target, len(r.targets))
	for i, target := range r.targets {
		result[i] = cloneTarget(target)
	}
	return result
}

func cloneTarget(target Target) Target {
	target.Operations = append([]Operation(nil), target.Operations...)
	return target
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func (target Target) canDelete() bool {
	if target.Safety == SafetyProtected || target.rule == ruleNone {
		return false
	}
	for _, operation := range target.Operations {
		if operation == OperationDelete {
			return true
		}
	}
	return false
}

func (target Target) allowsFile(relativePath string) bool {
	base := strings.ToLower(filepath.Base(relativePath))
	switch target.rule {
	case ruleOldFiles:
		return true
	case ruleWERReports:
		parts := strings.Split(filepath.ToSlash(relativePath), "/")
		if len(parts) == 0 {
			return false
		}
		first := strings.ToLower(parts[0])
		return first == "reportqueue" || first == "reportarchive"
	case ruleCrashDumps:
		return strings.HasSuffix(base, ".dmp") || strings.HasSuffix(base, ".hdmp")
	case ruleExplorer:
		return (strings.HasPrefix(base, "iconcache") || strings.HasPrefix(base, "thumbcache")) &&
			(strings.HasSuffix(base, ".db") || strings.HasSuffix(base, ".db-wal") || strings.HasSuffix(base, ".db-shm"))
	default:
		return false
	}
}
